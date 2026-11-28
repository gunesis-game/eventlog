// docs/code/eventlog.md#prepareloggo

package eventlog

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
)

func PrepareLog[TEvent Event, TChannel Channel](ctx context.Context, newEvent func(chan<- func() error) TEvent, newChannel func(chan Event, chan *ChannelError) TChannel) (TEvent, TChannel, error) {
	var event TEvent
	var channel TChannel
	if ctx == nil {
		return event, channel, errors.New("eventlog: nil Context")
	}
	if err := ctx.Err(); err != nil {
		return event, channel, err
	}
	settings, err := currentConfig()
	if err != nil {
		return event, channel, err
	}
	rt, err := sharedLogRuntime(ctx, settings)
	if err != nil {
		return event, channel, err
	}
	return prepareInRuntime[TEvent, TChannel](ctx, rt, newEvent, newChannel)
}

func prepareInRuntime[TEvent Event, TChannel Channel](ctx context.Context, rt *logRuntime, newEvent func(chan<- func() error) TEvent, newChannel func(chan Event, chan *ChannelError) TChannel) (TEvent, TChannel, error) {
	var zeroEvent TEvent
	var zeroChannel TChannel
	eventType, err := requireStructPointer(reflect.TypeFor[TEvent](), "TEvent")
	if err != nil {
		return zeroEvent, zeroChannel, err
	}
	if _, err := requireStructPointer(reflect.TypeFor[TChannel](), "TChannel"); err != nil {
		return zeroEvent, zeroChannel, err
	}
	if newEvent == nil || newChannel == nil {
		return zeroEvent, zeroChannel, errors.New("eventlog: Event and Channel factories must not be nil")
	}

	eventSchema, err := resolveSchema(reflect.New(eventType.Elem()).Interface())
	if err != nil {
		return zeroEvent, zeroChannel, fmt.Errorf("eventlog: Event: %w", err)
	}
	if eventSchema, err = rt.registry.register(eventSchema); err != nil {
		return zeroEvent, zeroChannel, err
	}
	runtime, err := resolveChannel(rt, newChannel)
	if err != nil {
		return zeroEvent, zeroChannel, err
	}
	liveChannel, ok := runtime.live.(TChannel)
	if !ok {
		return zeroEvent, zeroChannel, fmt.Errorf("eventlog: Channel %s is prepared as %T, not %s", runtime.id, runtime.live, reflect.TypeFor[TChannel]())
	}
	candidate, err := constructEvent(newEvent, runtime, eventSchema)
	if err != nil {
		return zeroEvent, zeroChannel, err
	}
	if err := ctx.Err(); err != nil {
		return zeroEvent, zeroChannel, err
	}
	liveEvent, ok := runtime.adoptEvent(candidate).event.(TEvent)
	if !ok {
		return zeroEvent, zeroChannel, fmt.Errorf("eventlog: Event %s is prepared as another type", candidate.id)
	}
	return liveEvent, liveChannel, nil
}

func requireStructPointer(t reflect.Type, label string) (reflect.Type, error) {
	if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct {
		return nil, fmt.Errorf("eventlog: %s must be a pointer to a struct type, got %s", label, t)
	}
	return t, nil
}

func resolveChannel[TChannel Channel](rt *logRuntime, newChannel func(chan Event, chan *ChannelError) TChannel) (*channelRuntime, error) {
	notifications := make(chan Event, rt.policy.notificationBuffer)
	errs := make(chan *ChannelError)
	candidate, err := callFactory(func() TChannel {
		return newChannel(notifications, errs)
	})
	if err != nil {
		return nil, fmt.Errorf("eventlog: Channel factory: %w", err)
	}
	schema, err := resolveSchema(candidate)
	if err != nil {
		return nil, fmt.Errorf("eventlog: Channel: %w", err)
	}
	_, raw, err := fieldschema.Capture(schema, reflect.ValueOf(candidate))
	if err != nil {
		return nil, fmt.Errorf("eventlog: Channel: %w", err)
	}
	id, err := identity.Derive(identity.ChannelDomain, schema.Descriptor(), raw)
	if err != nil {
		return nil, fmt.Errorf("eventlog: Channel: %w", err)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if runtime := rt.channels[id]; runtime != nil {
		return runtime, nil
	}
	runtime := newChannelRuntime(rt, id, raw, schema, candidate, notifications, errs)
	rt.channels[id] = runtime
	rt.startWorker(newChannelReader(runtime).run)
	runtime.processor = newTransactionProcessor(runtime)
	rt.startWorker(runtime.processor.runIntake)
	rt.startWorker(runtime.processor.run)
	return runtime, nil
}

func constructEvent[TEvent Event](newEvent func(chan<- func() error) TEvent, runtime *channelRuntime, schema *fieldschema.Schema) (*liveEvent, error) {
	candidate, err := callFactory(func() TEvent {
		return newEvent(runtime.transactions)
	})
	if err != nil {
		return nil, fmt.Errorf("eventlog: Event factory: %w", err)
	}
	if candidate.Transaction() != (chan<- func() error)(runtime.transactions) {
		return nil, errors.New("eventlog: Event.Transaction() must return the channel its factory received")
	}
	own, err := resolveSchema(candidate)
	if err != nil {
		return nil, fmt.Errorf("eventlog: Event: %w", err)
	}
	if !own.SameShape(schema) {
		return nil, fmt.Errorf("%w: %s", ErrSchemaConflict, schema.Key())
	}
	instance := reflect.ValueOf(candidate)
	_, raw, err := fieldschema.Capture(schema, instance)
	if err != nil {
		return nil, fmt.Errorf("eventlog: Event: %w", err)
	}
	id, err := identity.Derive(identity.EventDomain, schema.Descriptor(), raw)
	if err != nil {
		return nil, fmt.Errorf("eventlog: Event: %w", err)
	}
	return &liveEvent{id: id, identity: raw, schema: schema, instance: instance, event: candidate}, nil
}

func callFactory[T any](construct func() T) (result T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panicked: %v", recovered)
		}
	}()
	result = construct()
	value := reflect.ValueOf(result)
	if !value.IsValid() || value.IsNil() {
		return result, errors.New("returned nil")
	}
	return result, nil
}
