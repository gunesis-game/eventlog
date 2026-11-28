// docs/code/eventlog.md#transactionprocessorgo

package eventlog

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/storage"
)

var errChannelChangeWithoutEvent = errors.New("a transaction that changes the Channel must also change an Event")

type transactionProcessor struct {
	channel   *channelRuntime
	pending   chan func() error
	failures  chan *ChannelError
	resumed   chan struct{}
	committed uint64
}

func newTransactionProcessor(channel *channelRuntime) *transactionProcessor {
	return &transactionProcessor{
		channel:  channel,
		pending:  make(chan func() error, channel.rt.policy.transactionBuffer),
		failures: make(chan *ChannelError),
		resumed:  make(chan struct{}),
	}
}

func (p *transactionProcessor) runIntake() {
	c := p.channel
	var held func() error
	holding := false
	for {
		var pending chan func() error
		var incoming chan func() error
		if holding {
			pending = p.pending
		} else {
			incoming = c.transactions
		}
		select {
		case fn := <-incoming:
			held, holding = fn, true
		case pending <- held:
			held, holding = nil, false
		case failure := <-p.failures:
			held, holding = nil, false
			p.discardPending()
			p.pauseUntilReceived(failure)
			p.resumed <- struct{}{}
		case <-c.rt.closed:
			return
		}
	}
}

func (p *transactionProcessor) discardPending() {
	for {
		select {
		case <-p.pending:
		default:
			return
		}
	}
}

func (p *transactionProcessor) pauseUntilReceived(failure *ChannelError) {
	c := p.channel
	c.streamMu.RLock()
	defer c.streamMu.RUnlock()
	if c.streamsClosed {
		return
	}
	defer func() {
		_ = recover()
	}()
	for {
		select {
		case <-c.transactions:
		case c.errs <- failure:
			return
		case <-c.rt.closed:
			return
		}
	}
}

type liveState struct {
	channel    fieldschema.Snapshot
	channelRaw identity.UUID
	events     []*liveEvent
	snapshots  []fieldschema.Snapshot
	raws       []identity.UUID
}

type pendingOccurrence struct {
	event    *liveEvent
	snapshot fieldschema.Snapshot
	channel  fieldschema.Snapshot
}

type transactionBatch struct {
	occurrences     []pendingOccurrence
	channelOriginal fieldschema.Snapshot
	originals       map[*liveEvent]fieldschema.Snapshot
	order           []*liveEvent
}

func (p *transactionProcessor) run() {
	c := p.channel
	for {
		select {
		case first := <-p.pending:
			select {
			case <-c.converged:
				p.applyConverged()
			default:
			}
			p.processBatch(first)
		case <-c.converged:
			p.applyConverged()
		case <-c.rt.closed:
			return
		}
	}
}

func (p *transactionProcessor) applyConverged() {
	c := p.channel
	self := c.rt.store.Device()
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.staleEvents {
		delete(c.staleEvents, id)
		live, current := c.byID[id], c.current[id]
		if live != nil && !current.supersededBy(self, live.committed) {
			restoreChanged(live.schema, live.instance, current.snapshot)
		}
	}
	if c.staleChannel {
		c.staleChannel = false
		if !c.currentChannel.supersededBy(self, p.committed) {
			restoreChanged(c.schema, c.instance, c.currentChannel.channel)
		}
	}
}

func restoreChanged(schema *fieldschema.Schema, instance reflect.Value, snapshot fieldschema.Snapshot) {
	current, _, err := fieldschema.Capture(schema, instance)
	for i, binding := range schema.Fields {
		if binding.Role == fieldschema.RoleIdentity || err == nil && current[i] == snapshot[i] {
			continue
		}
		_ = fieldschema.Decode(binding, schema.FieldValue(instance, binding), snapshot[i])
	}
}

func (p *transactionProcessor) processBatch(first func() error) {
	c := p.channel
	batch := &transactionBatch{originals: make(map[*liveEvent]fieldschema.Snapshot)}
	next := first
	for applied := 1; ; applied++ {
		if failure := p.apply(batch, next); failure != nil {
			if commitFailure := p.commit(batch); commitFailure != nil {
				commitFailure.Cause = errors.Join(commitFailure.Cause, failure)
				failure = commitFailure
			}
			p.reject(failure)
			return
		}
		if applied >= c.rt.policy.batchLimit {
			break
		}
		select {
		case next = <-p.pending:
			continue
		default:
		}
		break
	}
	if failure := p.commit(batch); failure != nil {
		p.reject(failure)
	}
}

func (p *transactionProcessor) apply(batch *transactionBatch, fn func() error) *ChannelError {
	c := p.channel
	before, err := p.capture(c.liveEvents())
	if err != nil {
		return c.newError(InvalidState, fmt.Errorf("live state is invalid before the transaction: %w", err), nil)
	}
	if kind, cause := runTransaction(fn); cause != nil {
		return p.rollback(before, kind, cause)
	}
	after, err := p.capture(before.events)
	if err != nil {
		return p.rollback(before, InvalidState, err)
	}
	if after.channelRaw != c.identity {
		return p.rollback(before, InvalidState, fmt.Errorf("channel identity field %q was changed", c.schema.IdentityField().Name))
	}
	var changed []int
	for i, event := range before.events {
		if after.raws[i] != event.identity {
			return p.rollback(before, InvalidState, fmt.Errorf("%s identity field %q was changed", event.schema.Key(), event.schema.IdentityField().Name))
		}
		if !after.snapshots[i].Equal(before.snapshots[i]) {
			changed = append(changed, i)
		}
	}
	channelChanged := !after.channel.Equal(before.channel)
	if channelChanged && len(changed) == 0 {
		return p.rollback(before, InvalidState, errChannelChangeWithoutEvent)
	}
	if len(changed) > 0 {
		if refusal := c.rt.store.WriteRefusal(); refusal != nil {
			return p.rollback(before, WriteNotPermitted, refusal)
		}
	}
	if len(changed) > 0 && batch.channelOriginal == nil {
		batch.channelOriginal = before.channel
	}
	for _, i := range changed {
		event := before.events[i]
		if _, seen := batch.originals[event]; !seen {
			batch.originals[event] = before.snapshots[i]
			batch.order = append(batch.order, event)
		}
		batch.occurrences = append(batch.occurrences, pendingOccurrence{event: event, snapshot: after.snapshots[i], channel: after.channel})
	}
	return nil
}

func runTransaction(fn func() error) (kind ErrorKind, cause error) {
	if fn == nil {
		return TransactionRefused, errors.New("transaction function is nil")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			kind, cause = TransactionPanicked, fmt.Errorf("panic: %v", recovered)
		}
	}()
	if err := fn(); err != nil {
		return TransactionRefused, err
	}
	return 0, nil
}

func (p *transactionProcessor) capture(events []*liveEvent) (liveState, error) {
	c := p.channel
	state := liveState{events: events, snapshots: make([]fieldschema.Snapshot, len(events)), raws: make([]identity.UUID, len(events))}
	var err error
	if state.channel, state.channelRaw, err = fieldschema.Capture(c.schema, c.instance); err != nil {
		return state, fmt.Errorf("channel: %w", err)
	}
	for i, event := range events {
		if state.snapshots[i], state.raws[i], err = fieldschema.Capture(event.schema, event.instance); err != nil {
			return state, fmt.Errorf("%s: %w", event.schema.Key(), err)
		}
	}
	return state, nil
}

func (p *transactionProcessor) rollback(before liveState, kind ErrorKind, cause error) *ChannelError {
	c := p.channel
	var attempted []Event
	for i, event := range before.events {
		current, _, err := fieldschema.Capture(event.schema, event.instance)
		if err != nil || !current.Equal(before.snapshots[i]) {
			attempted = append(attempted, copyEvent(event))
		}
	}
	p.restore(before.channel, before.events, before.snapshots)
	return c.newError(kind, cause, attempted)
}

func (p *transactionProcessor) restore(channel fieldschema.Snapshot, events []*liveEvent, snapshots []fieldschema.Snapshot) {
	c := p.channel
	_ = fieldschema.Restore(c.schema, c.instance, channel)
	for i, event := range events {
		_ = fieldschema.Restore(event.schema, event.instance, snapshots[i])
	}
}

func copyEvent(event *liveEvent) Event {
	return fieldschema.CopySelected(event.schema, event.instance).Interface().(Event)
}

func (p *transactionProcessor) commit(batch *transactionBatch) *ChannelError {
	c := p.channel
	if len(batch.occurrences) == 0 {
		return nil
	}
	writes := make([]storage.OccurrenceWrite, len(batch.occurrences))
	for i, occurrence := range batch.occurrences {
		writes[i] = storage.OccurrenceWrite{
			ChannelFields: occurrence.channel.RecordFields(c.schema),
			EventID:       occurrence.event.id,
			EventType:     occurrence.event.schema.Key(),
			EventFields:   occurrence.snapshot.RecordFields(occurrence.event.schema),
		}
	}
	err := c.rt.store.AppendTransaction(storage.ChannelWrite{ID: c.id, Type: c.schema.Key()}, writes)
	if err == nil {
		p.committed = c.rt.store.Committed(c.id)
		first := p.committed - uint64(len(batch.occurrences)) + 1
		for i, occurrence := range batch.occurrences {
			occurrence.event.committed = first + uint64(i)
		}
		return nil
	}
	attempted := make([]Event, 0, len(batch.order))
	originals := make([]fieldschema.Snapshot, 0, len(batch.order))
	for _, event := range batch.order {
		attempted = append(attempted, copyEvent(event))
		originals = append(originals, batch.originals[event])
	}
	p.restore(batch.channelOriginal, batch.order, originals)
	return c.newError(CommitFailed, err, attempted)
}

func (p *transactionProcessor) reject(failure *ChannelError) {
	c := p.channel
	select {
	case p.failures <- failure:
	case <-c.rt.closed:
		return
	}
	select {
	case <-p.resumed:
	case <-c.rt.closed:
	}
}
