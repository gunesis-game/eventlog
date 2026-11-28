// docs/code/eventlog.md#readergo

package eventlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/gunesis-game/eventlog/internal/causal"
	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/record"
	"github.com/gunesis-game/eventlog/internal/storage"
)

type channelReader struct {
	channel         *channelRuntime
	self            identity.UUID
	delivered       map[string]uint64
	pending         map[identity.UUID][]*occurrence
	missing         map[identity.UUID]uint64
	channelFields   string
	channelSnapshot fieldschema.Snapshot
}

type occurrence struct {
	event    Event
	schema   *fieldschema.Schema
	instance reflect.Value
	snapshot fieldschema.Snapshot
	channel  fieldschema.Snapshot
	id       identity.UUID
	device   identity.UUID
	vector   map[string]uint64
	at       causal.Timestamp
}

func newChannelReader(channel *channelRuntime) *channelReader {
	return &channelReader{
		channel:   channel,
		self:      channel.rt.store.Device(),
		delivered: make(map[string]uint64),
		pending:   make(map[identity.UUID][]*occurrence),
		missing:   make(map[identity.UUID]uint64),
	}
}

func (r *channelReader) run() {
	store := r.channel.rt.store
	for _, key := range store.ChannelHistoryTypes(r.channel.id) {
		if _, err := r.awaitDecoder(key); err != nil {
			return
		}
	}
	for {
		changed := store.Changed()
		next, err := r.next()
		if errors.Is(err, errRuntimeStopped) {
			return
		}
		if err != nil {
			r.channel.terminate(r.channel.newError(ReaderFailed, err, nil))
			return
		}
		if next == nil {
			if !r.reportMissing() {
				return
			}
			select {
			case <-changed:
			case <-r.channel.rt.closed:
				return
			}
			continue
		}
		if err := r.deliverNext(next); err != nil {
			if !errors.Is(err, errRuntimeStopped) {
				r.channel.terminate(r.channel.newError(DeliveryFailed, err, []Event{next.event}))
			}
			return
		}
	}
}

func (r *channelReader) next() (*occurrence, error) {
	var best *occurrence
	for _, device := range append([]identity.UUID{r.self}, r.channel.rt.store.Devices()...) {
		head, err := r.head(device)
		if err != nil {
			return nil, err
		}
		if head != nil && r.ready(head) && (best == nil || head.before(best)) {
			best = head
		}
	}
	return best, nil
}

func (r *channelReader) head(device identity.UUID) (*occurrence, error) {
	if pending := r.pending[device]; len(pending) > 0 {
		return pending[0], nil
	}
	store := r.channel.rt.store
	position := int(r.delivered[device.String()])
	var entries []storage.Occurrence
	var frames [][]byte
	var err error
	if device == r.self {
		entries, frames, err = store.ReadOccurrences(r.channel.id, position, r.channel.rt.policy.readBatch)
		if err != nil {
			return nil, err
		}
	} else if entries, frames, err = store.DeviceOccurrences(device, r.channel.id, position, r.channel.rt.policy.readBatch); err != nil {
		return nil, nil
	}
	if len(entries) == 0 {
		return nil, nil
	}
	pending := make([]*occurrence, 0, len(entries))
	for i, entry := range entries {
		o, err := r.reconstruct(frames[i], entry, device)
		if err != nil {
			return nil, err
		}
		pending = append(pending, o)
	}
	r.pending[device] = pending
	return pending[0], nil
}

func (r *channelReader) ready(o *occurrence) bool {
	writer := o.device.String()
	for device, count := range o.vector {
		if device == writer {
			if count != r.delivered[device]+1 {
				return false
			}
		} else if count > r.delivered[device] {
			return false
		}
	}
	return true
}

func (o *occurrence) before(p *occurrence) bool {
	if c := o.at.Compare(p.at); c != 0 {
		return c < 0
	}
	return slices.Compare(o.device[:], p.device[:]) < 0
}

func (r *channelReader) deliverNext(o *occurrence) error {
	r.pending[o.device] = r.pending[o.device][1:]
	writer := o.device.String()
	r.delivered[writer]++
	if o.device != r.self {
		r.channel.rt.store.Delivered(r.channel.id, o.device, r.delivered[writer], o.at)
	}
	previous := r.channel.currentOf(o.id)
	concurrent := previous != nil && !descends(o.vector, previous.vector)
	winner, other := o, previous
	if concurrent && o.before(previous) {
		winner, other = previous, o
	}
	r.channel.converge(o, winner == o)
	if err := r.deliver(o.event); err != nil {
		return err
	}
	if !concurrent {
		return nil
	}
	conflict := r.channel.newError(ConcurrentChange,
		fmt.Errorf("occurrences from devices %s and %s were written without either knowing of the other; the one from %s holds the current state", winner.device, other.device, winner.device),
		[]Event{winner.copy(), other.copy()})
	if !r.channel.deliverError(conflict) {
		return errRuntimeStopped
	}
	return nil
}

func descends(v, u map[string]uint64) bool {
	for device, count := range u {
		if v[device] < count {
			return false
		}
	}
	return true
}

func (r *channelReader) reportMissing() bool {
	store := r.channel.rt.store
	for _, device := range store.Devices() {
		from, cause := store.DeviceHistory(device)
		if cause == nil {
			delete(r.missing, device)
			continue
		}
		if reported, ok := r.missing[device]; ok && reported == from {
			continue
		}
		if len(r.pending[device]) > 0 || !r.affectedBy(device) {
			continue
		}
		missing := r.channel.newError(HistoryMissing, fmt.Errorf("history of device %s is missing from sequence %d: %w", device, from, cause), nil)
		if !r.channel.deliverError(missing) {
			return false
		}
		r.missing[device] = from
	}
	return true
}

func (r *channelReader) affectedBy(device identity.UUID) bool {
	key := device.String()
	if r.delivered[key] > 0 {
		return true
	}
	for _, pending := range r.pending {
		if len(pending) > 0 && pending[0].vector[key] > r.delivered[key] {
			return true
		}
	}
	return false
}

func (r *channelReader) awaitDecoder(key fieldschema.TypeKey) (*fieldschema.Schema, error) {
	for {
		schema, changed := r.channel.rt.registry.lookup(key)
		if schema != nil {
			return schema, nil
		}
		select {
		case <-changed:
		case <-r.channel.rt.closed:
			return nil, errRuntimeStopped
		}
	}
}

func (r *channelReader) reconstruct(frame []byte, entry storage.Occurrence, device identity.UUID) (*occurrence, error) {
	var persisted record.Event
	if err := json.Unmarshal(frame, &persisted); err != nil {
		return nil, fmt.Errorf("decode occurrence %d of device %s: %w", entry.Sequence, device, err)
	}
	if persisted.Kind != record.KindEvent || persisted.Sequence != entry.Sequence || persisted.DeviceID != device.String() {
		return nil, fmt.Errorf("occurrence %d of device %s does not match its indexed Event record", entry.Sequence, device)
	}
	schema, err := r.awaitDecoder(entry.Type)
	if err != nil {
		return nil, err
	}
	instance, err := decodeFields(schema, persisted.Fields)
	if err != nil {
		return nil, fmt.Errorf("occurrence %d of %s: %w", entry.Sequence, entry.Type, err)
	}
	snapshot, raw, err := fieldschema.Capture(schema, instance)
	if err != nil {
		return nil, err
	}
	id, err := identity.Derive(identity.EventDomain, schema.Descriptor(), raw)
	if err != nil {
		return nil, err
	}
	if id != entry.EventID {
		return nil, fmt.Errorf("occurrence %d identity %s does not match its fields (%s)", entry.Sequence, entry.EventID, id)
	}
	event, ok := instance.Interface().(Event)
	if !ok {
		return nil, fmt.Errorf("%s does not implement Event", schema.Type)
	}
	channel, err := r.channelState(entry.ChannelFields)
	if err != nil {
		return nil, fmt.Errorf("occurrence %d of device %s: channel: %w", entry.Sequence, device, err)
	}
	return &occurrence{event: event, schema: schema, instance: instance, snapshot: snapshot, channel: channel, id: id, device: device, vector: persisted.Vector, at: persisted.HLC}, nil
}

func (r *channelReader) channelState(fields string) (fieldschema.Snapshot, error) {
	if r.channelSnapshot != nil && fields == r.channelFields {
		return r.channelSnapshot, nil
	}
	var persisted map[string]interface{}
	if err := json.Unmarshal([]byte(fields), &persisted); err != nil {
		return nil, err
	}
	instance, err := decodeFields(r.channel.schema, persisted)
	if err != nil {
		return nil, err
	}
	snapshot, _, err := fieldschema.Capture(r.channel.schema, instance)
	if err != nil {
		return nil, err
	}
	r.channelFields, r.channelSnapshot = fields, snapshot
	return snapshot, nil
}

func decodeFields(schema *fieldschema.Schema, fields map[string]interface{}) (reflect.Value, error) {
	if len(fields) != len(schema.Fields) {
		return reflect.Value{}, fmt.Errorf("%d fields, registered schema has %d", len(fields), len(schema.Fields))
	}
	instance := reflect.New(schema.Type)
	for _, binding := range schema.Fields {
		raw, ok := fields[binding.Name]
		if !ok {
			return reflect.Value{}, fmt.Errorf("lacks field %q", binding.Name)
		}
		value, err := fieldschema.ValueFromRecord(raw)
		if err != nil {
			return reflect.Value{}, err
		}
		if err := fieldschema.Decode(binding, schema.FieldValue(instance, binding), value); err != nil {
			return reflect.Value{}, err
		}
	}
	return instance, nil
}

func (o *occurrence) supersededBy(self identity.UUID, committed uint64) bool {
	return o.device == self && o.vector[self.String()] < committed
}

func (o *occurrence) copy() Event {
	return fieldschema.CopySelected(o.schema, o.instance).Interface().(Event)
}

func (r *channelReader) deliver(event Event) error {
	backoff := r.channel.rt.policy.deliveryBackoff
	var lastErr error
	for attempt := 1; attempt <= r.channel.rt.policy.deliveryAttempts; attempt++ {
		lastErr = r.sendNotification(event)
		if lastErr == nil || errors.Is(lastErr, errRuntimeStopped) {
			return lastErr
		}
		if attempt == r.channel.rt.policy.deliveryAttempts {
			break
		}
		select {
		case <-time.After(backoff):
		case <-r.channel.rt.closed:
			return errRuntimeStopped
		}
		backoff *= 2
	}
	return fmt.Errorf("notification delivery failed after %d attempts: %w", r.channel.rt.policy.deliveryAttempts, lastErr)
}

func (r *channelReader) sendNotification(event Event) (err error) {
	if fault := r.channel.rt.policy.deliveryFault; fault != nil {
		if err := fault(r.channel.id, event); err != nil {
			return err
		}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("send notification: %v", recovered)
		}
	}()
	select {
	case r.channel.notifications <- event:
		return nil
	case <-r.channel.rt.closed:
		return errRuntimeStopped
	}
}
