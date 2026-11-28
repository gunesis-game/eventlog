// docs/code/eventlog.md#typeregistrygo

package eventlog

import (
	"errors"
	"fmt"
	"sync"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
)

var ErrSchemaConflict = errors.New("eventlog: event type schema conflict")

type typeRegistry struct {
	mu      sync.Mutex
	byKey   map[fieldschema.TypeKey]*fieldschema.Schema
	changed chan struct{}
}

func newTypeRegistry() *typeRegistry {
	return &typeRegistry{byKey: make(map[fieldschema.TypeKey]*fieldschema.Schema), changed: make(chan struct{})}
}

func (r *typeRegistry) register(schema *fieldschema.Schema) (*fieldschema.Schema, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.byKey[schema.Key()]; ok {
		if !existing.SameShape(schema) {
			return nil, fmt.Errorf("%w: %s", ErrSchemaConflict, schema.Key())
		}
		return existing, nil
	}
	r.byKey[schema.Key()] = schema
	close(r.changed)
	r.changed = make(chan struct{})
	return schema, nil
}

func (r *typeRegistry) lookup(key fieldschema.TypeKey) (*fieldschema.Schema, <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if schema, ok := r.byKey[key]; ok {
		return schema, nil
	}
	return nil, r.changed
}
