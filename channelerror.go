// docs/code/eventlog.md#channelerrorgo

package eventlog

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
)

type ErrorKind int

const (
	TransactionRefused ErrorKind = iota + 1
	TransactionPanicked
	InvalidState
	CommitFailed
	ReaderFailed
	DeliveryFailed
	WriteNotPermitted
	ConcurrentChange
	HistoryMissing
)

func (k ErrorKind) String() string {
	switch k {
	case TransactionRefused:
		return "transaction refused"
	case TransactionPanicked:
		return "transaction panicked"
	case InvalidState:
		return "invalid state"
	case CommitFailed:
		return "commit failed"
	case ReaderFailed:
		return "reader failed"
	case DeliveryFailed:
		return "delivery failed"
	case WriteNotPermitted:
		return "write not permitted"
	case ConcurrentChange:
		return "concurrent change"
	case HistoryMissing:
		return "history missing"
	default:
		return fmt.Sprintf("ErrorKind(%d)", int(k))
	}
}

func (k ErrorKind) rejectsQueued() bool {
	switch k {
	case TransactionRefused, TransactionPanicked, InvalidState, CommitFailed, WriteNotPermitted:
		return true
	default:
		return false
	}
}

type ChannelError struct {
	Kind   ErrorKind
	Cause  error
	Events []Event

	channelID identity.UUID
}

func (e *ChannelError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "eventlog: channel %s: %s", e.channelID, e.Kind)
	if len(e.Events) > 0 {
		names := make([]string, 0, len(e.Events))
		for _, event := range e.Events {
			names = append(names, describeEvent(event))
		}
		fmt.Fprintf(&b, ": %s", strings.Join(names, ", "))
	}
	if e.Cause != nil {
		fmt.Fprintf(&b, ": %v", e.Cause)
	}
	if e.Kind.rejectsQueued() {
		b.WriteString("; transactions queued behind it are rejected")
	}
	return b.String()
}

func (e *ChannelError) Unwrap() error {
	return e.Cause
}

func describeEvent(event Event) string {
	value := reflect.ValueOf(event)
	name := value.Type().Elem().Name()
	schema, err := resolveSchema(event)
	if err != nil {
		return name
	}
	_, raw, err := fieldschema.Capture(schema, value)
	if err != nil || raw.IsZero() {
		return name
	}
	id, err := identity.Derive(identity.EventDomain, schema.Descriptor(), raw)
	if err != nil {
		return name
	}
	return name + " " + id.String()
}
