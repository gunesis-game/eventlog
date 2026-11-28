// docs/code/changeboard.md#sourcego

package changeboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/firebase"
)

type Source struct {
	database *firebase.Database
	path     string
	idToken  func(context.Context) (string, error)
}

func New(database *firebase.Database, logID string, idToken func(context.Context) (string, error)) *Source {
	return &Source{database: database, path: "eventlog/" + logID + "/devices", idToken: idToken}
}

func (s *Source) ChangeEvents(ctx context.Context) (<-chan filesystem.ChangeEvent, error) {
	token, err := s.idToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("change board sign-in: %w", err)
	}
	stream, err := s.database.Stream(ctx, s.path, token)
	if err != nil {
		var refused *firebase.DatabaseError
		if errors.As(err, &refused) {
			return nil, fmt.Errorf("change board: %w: %w", err, filesystem.ErrChangeEventsUnavailable)
		}
		return nil, fmt.Errorf("change board stream: %w", err)
	}
	events := make(chan filesystem.ChangeEvent)
	go forward(ctx, stream, events)
	return events, nil
}

func forward(ctx context.Context, stream *firebase.Stream, events chan<- filesystem.ChangeEvent) {
	defer close(events)
	defer stream.Close()
	for {
		event, err := stream.Next()
		if err != nil {
			return
		}
		if event.Type != firebase.Put && event.Type != firebase.Patch {
			return
		}
		for _, change := range changes(event) {
			select {
			case events <- change:
			case <-ctx.Done():
				return
			}
		}
	}
}

func changes(event firebase.Event) []filesystem.ChangeEvent {
	at := strings.FieldsFunc(event.Path, func(r rune) bool { return r == '/' })
	if event.Type == firebase.Put {
		return entries(len(at), event.Data)
	}
	var children map[string]json.RawMessage
	if err := json.Unmarshal(event.Data, &children); err != nil {
		return nil
	}
	var found []filesystem.ChangeEvent
	for _, key := range slices.Sorted(maps.Keys(children)) {
		found = append(found, entries(len(at)+1, children[key])...)
	}
	return found
}

func entries(depth int, data json.RawMessage) []filesystem.ChangeEvent {
	switch {
	case depth == 2:
		var entry filesystem.ChangeEvent
		if err := json.Unmarshal(data, &entry); err != nil || !filesystem.IsFilePath(entry.Path) || entry.Size < 0 {
			return nil
		}
		return []filesystem.ChangeEvent{entry}
	case depth < 2:
		var children map[string]json.RawMessage
		if err := json.Unmarshal(data, &children); err != nil {
			return nil
		}
		var found []filesystem.ChangeEvent
		for _, key := range slices.Sorted(maps.Keys(children)) {
			found = append(found, entries(depth+1, children[key])...)
		}
		return found
	default:
		return nil
	}
}
