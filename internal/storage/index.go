// docs/code/storage.md#indexgo

package storage

import (
	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
)

type Occurrence struct {
	Sequence      uint64
	EventID       identity.UUID
	ChannelID     identity.UUID
	Type          fieldschema.TypeKey
	ChannelFields string
	segment       *segment
	offset        int64
	length        int64
}

type channelSnapshot struct {
	typ    fieldschema.TypeKey
	fields string
}

type index struct {
	occurrences []*Occurrence
	byChannel   map[identity.UUID][]*Occurrence
	channels    map[identity.UUID]channelSnapshot
}

func newIndex() *index {
	return &index{byChannel: make(map[identity.UUID][]*Occurrence), channels: make(map[identity.UUID]channelSnapshot)}
}

func (x *index) add(occurrence *Occurrence) {
	x.occurrences = append(x.occurrences, occurrence)
	x.byChannel[occurrence.ChannelID] = append(x.byChannel[occurrence.ChannelID], occurrence)
}

func (x *index) occurrence(channelID identity.UUID, position int) (*Occurrence, bool) {
	list := x.byChannel[channelID]
	if position >= len(list) {
		return nil, false
	}
	return list[position], true
}

func (x *index) historyTypes(channelID identity.UUID) []fieldschema.TypeKey {
	seen := make(map[fieldschema.TypeKey]bool)
	var types []fieldschema.TypeKey
	for _, occurrence := range x.byChannel[channelID] {
		if !seen[occurrence.Type] {
			seen[occurrence.Type] = true
			types = append(types, occurrence.Type)
		}
	}
	return types
}

func (x *index) channel(id identity.UUID) (channelSnapshot, bool) {
	snapshot, ok := x.channels[id]
	return snapshot, ok
}

func (x *index) setChannel(id identity.UUID, snapshot channelSnapshot) {
	x.channels[id] = snapshot
}

func (x *index) relocate(bases map[*segment]int64, replacement *segment) {
	for _, occurrence := range x.occurrences {
		if base, ok := bases[occurrence.segment]; ok {
			occurrence.offset += base
			occurrence.segment = replacement
		}
	}
}

func (x *index) persisted(generation, committedSequence uint64) indexFile {
	file := indexFile{FormatVersion: indexFormatVersion, Generation: generation, CommittedSequence: committedSequence, Entries: make([]indexFileEntry, 0, len(x.occurrences))}
	for _, occurrence := range x.occurrences {
		file.Entries = append(file.Entries, indexFileEntry{
			Sequence:  occurrence.Sequence,
			EventID:   occurrence.EventID.String(),
			ChannelID: occurrence.ChannelID.String(),
			Segment:   segmentFileName(occurrence.segment.id),
			Offset:    occurrence.offset,
			Length:    occurrence.length,
		})
	}
	return file
}
