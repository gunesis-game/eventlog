// Package changeboard reads the change board of D-063: the "latest position
// per device" records the Google Drive backend keeps in Firebase Realtime
// Database at /eventlog/{logID}/devices/{uid}/{deviceID} = {"path", "size"}.
// It turns the board's server-sent event stream into the generic file-change
// events of the file-system boundary. It is a provider package: only the web
// backend behind the file-system boundary uses it.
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

// Source streams one log's change board as file-change events. It implements
// filesystem.ChangeEventSource.
type Source struct {
	database *firebase.Database
	path     string
	idToken  func(context.Context) (string, error)
}

// New returns a Source for the board of logID in database. idToken returns a
// current Firebase ID token for each new stream; a stream ends when its token
// expires, and the caller reconnects.
func New(database *firebase.Database, logID string, idToken func(context.Context) (string, error)) *Source {
	return &Source{database: database, path: "eventlog/" + logID + "/devices", idToken: idToken}
}

// ChangeEvents opens a stream of the board. Its first events are the board's
// current entries, a catch-up on connect, followed by each entry written
// while the stream is open. The channel closes when the stream ends: the
// context is done, the connection drops, the ID token expires, or the rules
// stop allowing the read. A database that refuses the stream, because it is
// switched off, over its plan's limits, or not shared with this account,
// is reported as filesystem.ErrChangeEventsUnavailable.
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

// forward sends the change events of each board event until the stream ends.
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

// changes returns the board entries a put or patch wrote, in path order.
// Board depth is uid, then device; an entry is written whole, so writes
// below an entry name no entry and yield nothing.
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

// entries returns the valid entries in data, the value at the given depth
// below the board. Deleted entries (null) and malformed ones are skipped:
// the board holds hints only, and storage stays authoritative.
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
