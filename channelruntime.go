// docs/code/eventlog.md#channelruntimego

package eventlog

import (
	"reflect"
	"sync"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
)

type liveEvent struct {
	id        identity.UUID
	identity  identity.UUID
	schema    *fieldschema.Schema
	instance  reflect.Value
	event     Event
	committed uint64
}

type channelRuntime struct {
	rt            *logRuntime
	id            identity.UUID
	identity      identity.UUID
	schema        *fieldschema.Schema
	live          Channel
	instance      reflect.Value
	notifications chan Event
	errs          chan *ChannelError
	transactions  chan func() error
	processor     *transactionProcessor

	mu             sync.Mutex
	events         []*liveEvent
	byID           map[identity.UUID]*liveEvent
	current        map[identity.UUID]*occurrence
	currentChannel *occurrence
	staleEvents    map[identity.UUID]struct{}
	staleChannel   bool
	converged      chan struct{}

	streamMu      sync.RWMutex
	streamsClosed bool
}

func newChannelRuntime(rt *logRuntime, id, raw identity.UUID, schema *fieldschema.Schema, live Channel, notifications chan Event, errs chan *ChannelError) *channelRuntime {
	return &channelRuntime{
		rt:            rt,
		id:            id,
		identity:      raw,
		schema:        schema,
		live:          live,
		instance:      reflect.ValueOf(live),
		notifications: notifications,
		errs:          errs,
		transactions:  make(chan func() error),
		byID:          make(map[identity.UUID]*liveEvent),
		current:       make(map[identity.UUID]*occurrence),
		staleEvents:   make(map[identity.UUID]struct{}),
		converged:     make(chan struct{}, 1),
	}
}

func (c *channelRuntime) adoptEvent(candidate *liveEvent) *liveEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.byID[candidate.id]; ok {
		return existing
	}
	if current := c.current[candidate.id]; current != nil {
		restoreChanged(candidate.schema, candidate.instance, current.snapshot)
	}
	c.byID[candidate.id] = candidate
	c.events = append(c.events, candidate)
	return candidate
}

func (c *channelRuntime) currentOf(id identity.UUID) *occurrence {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current[id]
}

func (c *channelRuntime) converge(o *occurrence, current bool) {
	c.mu.Lock()
	if current {
		c.current[o.id] = o
		c.staleEvents[o.id] = struct{}{}
	}
	if c.currentChannel == nil || c.currentChannel.before(o) {
		c.currentChannel = o
		c.staleChannel = true
	}
	c.mu.Unlock()
	select {
	case c.converged <- struct{}{}:
	default:
	}
}

func (c *channelRuntime) liveEvents() []*liveEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*liveEvent(nil), c.events...)
}

func (c *channelRuntime) newError(kind ErrorKind, cause error, events []Event) *ChannelError {
	return &ChannelError{Kind: kind, Cause: cause, Events: events, channelID: c.id}
}

func (c *channelRuntime) deliverError(err *ChannelError) (delivered bool) {
	c.streamMu.RLock()
	defer c.streamMu.RUnlock()
	if c.streamsClosed {
		return false
	}
	defer func() {
		if recover() != nil {
			delivered = false
		}
	}()
	select {
	case c.errs <- err:
		return true
	case <-c.rt.closed:
		return false
	}
}

func (c *channelRuntime) terminate(err *ChannelError) {
	c.deliverError(err)
	c.streamMu.Lock()
	defer c.streamMu.Unlock()
	if c.streamsClosed {
		return
	}
	c.streamsClosed = true
	closeQuietly(c.errs)
	closeQuietly(c.notifications)
}

func closeQuietly[T any](ch chan T) {
	defer func() {
		_ = recover()
	}()
	close(ch)
}
