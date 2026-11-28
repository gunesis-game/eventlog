// docs/code/filesystem.md#changeeventbackendgo

package filesystem

import "context"

type changeEventBackend struct {
	Backend
	source ChangeEventSource
}

func WithChangeEvents(backend Backend, source ChangeEventSource) Backend {
	return &changeEventBackend{Backend: backend, source: source}
}

func (b *changeEventBackend) ChangeEvents(ctx context.Context) (<-chan ChangeEvent, error) {
	return b.source.ChangeEvents(ctx)
}
