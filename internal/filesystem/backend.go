// docs/code/filesystem.md#backendgo

package filesystem

import (
	"context"
	"errors"
	"net/http"
)

var ErrLocked = errors.New("lock is held")

var ErrChangeEventsUnavailable = errors.New("change events unavailable")

type ChangeEvent struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type ChangeEventSource interface {
	ChangeEvents(context.Context) (<-chan ChangeEvent, error)
}

type Entry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
}

type Backend interface {
	MakeDirectory(path string) error
	CreateExclusive(path string) error
	Read(path string, offset, length int64) ([]byte, error)
	Append(path string, data []byte) (int64, error)
	Truncate(path string, size int64) error
	Sync(path string) error
	Replace(path string, data []byte) error
	Rename(from, to string) error
	Remove(path string) error
	List(path string) ([]Entry, error)
	Lock(name string) error
	Unlock(name string) error
	Close() error
}

func unencryptedHTTP2() *http.Protocols {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	return protocols
}
