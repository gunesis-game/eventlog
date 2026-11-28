// docs/code/eventlog.md#eventgo

package eventlog

type Event interface {
	Fields() Fields
	Transaction() chan<- func() error
}
