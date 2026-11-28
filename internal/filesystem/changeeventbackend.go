package filesystem

import "context"

// changeEventBackend is a Backend with a separate source of change events.
type changeEventBackend struct {
	Backend
	source ChangeEventSource
}

// WithChangeEvents returns backend with source as its change-event capability,
// so the Server streams source's events on /events (D-063). The Drive backend
// composes its file operations with the change board this way.
func WithChangeEvents(backend Backend, source ChangeEventSource) Backend {
	return &changeEventBackend{Backend: backend, source: source}
}

// ChangeEvents opens a stream from the change-event source.
func (b *changeEventBackend) ChangeEvents(ctx context.Context) (<-chan ChangeEvent, error) {
	return b.source.ChangeEvents(ctx)
}
