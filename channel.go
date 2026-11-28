// docs/code/eventlog.md#channelgo

package eventlog

type Channel interface {
	Fields() Fields
	Notifications() <-chan Event
	Errors() <-chan *ChannelError
}
