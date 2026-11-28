// docs/code/storage.md#recoverygo

package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gunesis-game/eventlog/internal/causal"
	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/record"
)

var errCorruptStorage = errors.New("corrupt storage")

type recovery struct {
	files        *filesystem.Client
	validator    *record.Validator
	device       identity.UUID
	readOnly     bool
	empty        bool
	index        *index
	nextSequence uint64
	manifest     manifest
	finalized    []*segment
	active       *segment
	indexRebuilt bool
	vectors      map[identity.UUID]map[string]uint64
	lastHLC      causal.Timestamp

	tolerant     bool
	limit        *logPosition
	damage       error
	damagedFrom  uint64
	current      int
	committedEnd logPosition
	failedAt     logPosition
}

type logPosition struct {
	segment int
	offset  int64
}

func newRecovery(files *filesystem.Client, validator *record.Validator, device identity.UUID, readOnly bool) *recovery {
	return &recovery{files: files, validator: validator, device: device, readOnly: readOnly, index: newIndex(), nextSequence: 1, vectors: make(map[identity.UUID]map[string]uint64)}
}

func newOtherDeviceRecovery(files *filesystem.Client, validator *record.Validator, device identity.UUID) *recovery {
	r := newRecovery(files, validator, device, true)
	r.tolerant = true
	return r
}

func (r *recovery) run() (*recovery, error) {
	m, err := r.resolveManifest()
	if err != nil {
		if r.tolerant && errors.Is(err, errCorruptStorage) {
			empty := emptyRecovery()
			empty.damage, empty.damagedFrom = err, 1
			return empty, nil
		}
		return nil, err
	}
	r.manifest = m
	if r.empty {
		r.active = &segment{id: 1, path: segmentPath(1)}
		return r, nil
	}
	for i, name := range m.Segments {
		if r.limit != nil && (i > r.limit.segment || i == r.limit.segment && r.limit.offset == 0) {
			break
		}
		if err := r.recoverSegment(i, name, i == len(m.Segments)-1); err != nil {
			if r.tolerant && r.limit == nil && errors.Is(err, errCorruptStorage) {
				return r.readablePrefix(err)
			}
			return nil, err
		}
	}
	if r.active == nil {
		r.active = &segment{id: 0, path: ""}
	}
	if r.readOnly {
		return r, nil
	}
	if r.indexRebuilt, err = r.index.persisted(r.manifest.Generation, r.nextSequence-1).reconcile(r.files); err != nil {
		return nil, err
	}
	r.cleanOrphans()
	return r, nil
}

func (r *recovery) resolveManifest() (manifest, error) {
	m, err := readManifest(r.files)
	if err == nil {
		return m, nil
	}
	missing := errors.Is(err, fs.ErrNotExist)
	ids, listErr := r.listSegmentIDs()
	if listErr != nil {
		return manifest{}, listErr
	}
	if len(ids) == 0 {
		if !missing {
			return manifest{}, fmt.Errorf("%w: manifest is unusable and no segments exist: %v", errCorruptStorage, err)
		}
		fresh := freshManifest()
		if r.readOnly {
			r.empty = true
			return fresh, nil
		}
		if err := r.files.CreateExclusive(segmentPath(1)); err != nil {
			return manifest{}, err
		}
		return fresh, writeManifest(r.files, fresh)
	}
	rebuilt := manifest{FormatVersion: manifestFormatVersion, Generation: 1, NextSegmentID: ids[len(ids)-1] + 1}
	for _, id := range ids {
		rebuilt.Segments = append(rebuilt.Segments, segmentFileName(id))
	}
	if chainErr := r.checkUnambiguousChain(ids); chainErr != nil {
		return manifest{}, fmt.Errorf("%w: manifest unusable (%v) and segments are ambiguous: %v", errCorruptStorage, err, chainErr)
	}
	if r.readOnly {
		return rebuilt, nil
	}
	return rebuilt, writeManifest(r.files, rebuilt)
}

func (r *recovery) readablePrefix(cause error) (*recovery, error) {
	limited := newOtherDeviceRecovery(r.files, r.validator, r.device)
	limited.limit = &r.failedAt
	readable, err := limited.run()
	if err != nil {
		return nil, err
	}
	readable.damage, readable.damagedFrom = cause, readable.nextSequence
	return readable, nil
}

func freshManifest() manifest {
	return manifest{FormatVersion: manifestFormatVersion, Generation: 1, Segments: []string{segmentFileName(1)}, NextSegmentID: 2}
}

func emptyRecovery() *recovery {
	return &recovery{index: newIndex(), nextSequence: 1, readOnly: true, empty: true, manifest: freshManifest(), active: &segment{id: 1, path: segmentPath(1)}, vectors: make(map[identity.UUID]map[string]uint64)}
}

func (r *recovery) listSegmentIDs() ([]uint64, error) {
	entries, err := r.files.List(segmentsDirName)
	if errors.Is(err, fs.ErrNotExist) && r.readOnly {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list segments: %w", err)
	}
	var ids []uint64
	for _, entry := range entries {
		if entry.Dir || strings.HasSuffix(entry.Name, temporaryFileSuffix) {
			continue
		}
		id, err := segmentIDFromName(entry.Name)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})
	return ids, nil
}

func (r *recovery) checkUnambiguousChain(ids []uint64) error {
	expected := uint64(1)
	for i, id := range ids {
		data, err := r.files.Read(segmentPath(id), 0, -1)
		if err != nil {
			return err
		}
		result, err := record.ValidateStream(data, r.validator, expected)
		if err != nil {
			return fmt.Errorf("segment %d: %w", id, err)
		}
		if result.IncompleteStart != nil && i != len(ids)-1 {
			return fmt.Errorf("segment %d has an incomplete transaction but is not last", id)
		}
		expected = result.CommittedSequence + 1
	}
	return nil
}

func (r *recovery) recoverSegment(i int, name string, last bool) error {
	id, err := segmentIDFromName(name)
	if err != nil {
		return err
	}
	r.current = i
	r.failedAt = logPosition{segment: i}
	path := segmentPath(id)
	data, err := r.files.Read(path, 0, -1)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: manifest segment %s: %w", errCorruptStorage, name, err)
	}
	if err != nil {
		return fmt.Errorf("read segment %s: %w", name, err)
	}
	if r.limit != nil && r.limit.segment == i && r.limit.offset < int64(len(data)) {
		data, last = data[:r.limit.offset], true
	}
	result, err := record.ValidateStream(data, r.validator, r.nextSequence)
	if err != nil {
		r.failedAt.offset = result.CommittedOffset
		return fmt.Errorf("%w: segment %s: %v", errCorruptStorage, name, err)
	}
	seg := &segment{id: id, path: path, size: int64(len(data))}
	if result.IncompleteStart != nil {
		if !last {
			r.failedAt.offset = *result.IncompleteStart
			return fmt.Errorf("%w: finalized segment %s ends with an incomplete transaction", errCorruptStorage, name)
		}
		if err := r.truncate(path, *result.IncompleteStart); err != nil {
			return err
		}
		data = data[:*result.IncompleteStart]
		seg.size = *result.IncompleteStart
	}
	r.committedEnd = logPosition{segment: i}
	if err := r.indexSegment(seg, data, 0); err != nil {
		r.failedAt = r.committedEnd
		return fmt.Errorf("%w: segment %s: %v", errCorruptStorage, name, err)
	}
	r.nextSequence = result.CommittedSequence + 1
	if last {
		r.active = seg
	} else {
		r.finalized = append(r.finalized, seg)
	}
	return nil
}

func (r *recovery) truncate(path string, size int64) error {
	if r.readOnly {
		return nil
	}
	if err := r.files.Truncate(path, size); err != nil {
		return err
	}
	return r.files.Sync(path)
}

func (r *recovery) indexSegment(seg *segment, data []byte, base int64) error {
	offset := int64(0)
	for offset < int64(len(data)) {
		end := offset
		for data[end] != '\n' {
			end++
		}
		raw := data[offset:end]
		if !utf8.Valid(raw) {
			return fmt.Errorf("record at byte offset %d is not valid UTF-8", base+offset)
		}
		kind, err := r.indexRecord(seg, raw, base+offset)
		if err != nil {
			return fmt.Errorf("record at byte offset %d: %w", base+offset, err)
		}
		offset = end + 1
		if kind == record.KindCommit {
			r.committedEnd = logPosition{segment: r.current, offset: base + offset}
		}
	}
	return nil
}

func (r *recovery) indexRecord(seg *segment, raw []byte, offset int64) (string, error) {
	var header struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return "", err
	}
	return header.Kind, r.indexKind(header.Kind, seg, raw, offset)
}

func (r *recovery) indexKind(kind string, seg *segment, raw []byte, offset int64) error {
	switch kind {
	case record.KindChannel:
		var channel record.Channel
		if err := json.Unmarshal(raw, &channel); err != nil {
			return err
		}
		id, err := identity.ParseUUID(channel.ID)
		if err != nil {
			return err
		}
		if err := validateRecordFields(channel.Fields); err != nil {
			return err
		}
		typ := fieldschema.TypeKey{PackagePath: channel.Type.PackagePath, Name: channel.Type.Name}
		if existing, ok := r.index.channel(id); ok && existing.typ != typ {
			return fmt.Errorf("channel %s changes type from %s to %s", id, existing.typ, typ)
		}
		fields, err := canonicalRecordFields(channel.Fields)
		if err != nil {
			return err
		}
		r.index.setChannel(id, channelSnapshot{typ: typ, fields: fields})
	case record.KindEvent:
		var event record.Event
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		id, err := identity.ParseUUID(event.ID)
		if err != nil {
			return err
		}
		channelID, err := identity.ParseUUID(event.ChannelID)
		if err != nil {
			return err
		}
		channel, ok := r.index.channel(channelID)
		if !ok {
			return fmt.Errorf("event %s references unknown channel %s", id, channelID)
		}
		if err := validateRecordFields(event.Fields); err != nil {
			return err
		}
		if err := r.checkCausal(event, channelID); err != nil {
			return fmt.Errorf("event %s: %w", id, err)
		}
		r.index.add(&Occurrence{Sequence: event.Sequence, EventID: id, ChannelID: channelID, Type: fieldschema.TypeKey{PackagePath: event.Type.PackagePath, Name: event.Type.Name}, ChannelFields: channel.fields, segment: seg, offset: offset, length: int64(len(raw)) + 1})
	}
	return nil
}

func (r *recovery) checkCausal(event record.Event, channelID identity.UUID) error {
	device := r.device.String()
	if event.DeviceID != device {
		return fmt.Errorf("written by device %s, not %s", event.DeviceID, device)
	}
	vector := r.vectors[channelID]
	count := vector[device] + 1
	if event.Vector[device] != count {
		return fmt.Errorf("version vector counts %d of this device's occurrences of channel %s, want %d", event.Vector[device], channelID, count)
	}
	if event.HLC.Compare(r.lastHLC) != 1 {
		return fmt.Errorf("clock reading %+v does not follow %+v", event.HLC, r.lastHLC)
	}
	if vector == nil {
		vector = make(map[string]uint64)
		r.vectors[channelID] = vector
	}
	for d, c := range event.Vector {
		vector[d] = max(vector[d], c)
	}
	r.lastHLC = event.HLC
	return nil
}

func validateRecordFields(fields map[string]interface{}) error {
	for name, raw := range fields {
		value, err := fieldschema.ValueFromRecord(raw)
		if err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
		if err := fieldschema.ValidatePersisted(value); err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
	}
	return nil
}

func canonicalRecordFields(fields map[string]interface{}) (string, error) {
	canonical := make(map[string]interface{}, len(fields))
	for name, raw := range fields {
		value, err := fieldschema.ValueFromRecord(raw)
		if err != nil {
			return "", err
		}
		canonical[name] = value
	}
	encoded, err := json.Marshal(canonical)
	return string(encoded), err
}

func (r *recovery) cleanOrphans() {
	listed := make(map[string]bool, len(r.manifest.Segments))
	for _, name := range r.manifest.Segments {
		listed[name] = true
	}
	for _, dir := range []string{"", segmentsDirName} {
		entries, err := r.files.List(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.Dir {
				continue
			}
			orphanSegment := dir == segmentsDirName && segmentFileNamePattern.MatchString(entry.Name) && !listed[entry.Name]
			if strings.HasSuffix(entry.Name, temporaryFileSuffix) || orphanSegment {
				_ = r.files.Remove(path.Join(dir, entry.Name))
			}
		}
	}
}
