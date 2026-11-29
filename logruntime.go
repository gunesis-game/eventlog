// docs/code/eventlog.md#logruntimego

package eventlog

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gunesis-game/eventlog/internal/causal"
	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/storage"
)

var errRuntimeStopped = errors.New("eventlog runtime stopped")

type runtimePolicy struct {
	notificationBuffer int
	readBatch          int
	transactionBuffer  int
	batchLimit         int
	deliveryAttempts   int
	deliveryBackoff    time.Duration
	deliveryFault      func(channelID identity.UUID, event Event) error
}

func defaultRuntimePolicy() runtimePolicy {
	return runtimePolicy{
		notificationBuffer: 64,
		readBatch:          64,
		transactionBuffer:  64,
		batchLimit:         64,
		deliveryAttempts:   5,
		deliveryBackoff:    10 * time.Millisecond,
	}
}

type logRuntime struct {
	store    occurrenceStore
	registry *typeRegistry
	policy   runtimePolicy

	mu       sync.Mutex
	channels map[identity.UUID]*channelRuntime

	closed    chan struct{}
	closeOnce sync.Once
	workers   sync.WaitGroup
}

type occurrenceStore interface {
	AppendTransaction(channel storage.ChannelWrite, occurrences []storage.OccurrenceWrite) error
	Device() identity.UUID
	Devices() []identity.UUID
	Changed() <-chan struct{}
	ReadOccurrences(channelID identity.UUID, position, limit int) ([]storage.Occurrence, [][]byte, error)
	DeviceOccurrences(device, channelID identity.UUID, position, limit int) ([]storage.Occurrence, [][]byte, error)
	DeviceHistory(device identity.UUID) (missingFrom uint64, cause error)
	Delivered(channelID, device identity.UUID, count uint64, at causal.Timestamp)
	Committed(channelID identity.UUID) uint64
	ChannelHistoryTypes(channelID identity.UUID) []fieldschema.TypeKey
	WriteRefusal() error
	Close() error
}

func openLogRuntime(directory string, storeOptions storage.Options, policy runtimePolicy) (*logRuntime, error) {
	store, err := storage.Open(directory, storeOptions)
	if err != nil {
		return nil, err
	}
	return newLogRuntime(store, policy), nil
}

func newLogRuntime(store occurrenceStore, policy runtimePolicy) *logRuntime {
	return &logRuntime{
		store:    store,
		registry: newTypeRegistry(),
		policy:   policy,
		channels: make(map[identity.UUID]*channelRuntime),
		closed:   make(chan struct{}),
	}
}

func (rt *logRuntime) startWorker(work func()) {
	rt.workers.Add(1)
	go func() {
		defer rt.workers.Done()
		work()
	}()
}

func (rt *logRuntime) close() error {
	var err error
	rt.closeOnce.Do(func() {
		close(rt.closed)
		rt.workers.Wait()
		err = rt.store.Close()
	})
	return err
}

var processLog struct {
	mu      sync.Mutex
	runtime *logRuntime
	pending *runtimeInitialization
}

type runtimeInitialization struct {
	done    chan struct{}
	runtime *logRuntime
	err     error
}

func sharedLogRuntime(ctx context.Context, settings *configSettings) (*logRuntime, error) {
	if settings.webStorage {
		return nil, errors.New("eventlog: web storage backend is not initialized")
	}
	processLog.mu.Lock()
	if rt := processLog.runtime; rt != nil {
		processLog.mu.Unlock()
		return rt, nil
	}
	attempt := processLog.pending
	if attempt == nil {
		attempt = &runtimeInitialization{done: make(chan struct{})}
		processLog.pending = attempt
		go initializeProcessRuntime(attempt, settings.storageDirectory)
	}
	processLog.mu.Unlock()
	select {
	case <-attempt.done:
		return attempt.runtime, attempt.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func initializeProcessRuntime(attempt *runtimeInitialization, directory string) {
	rt, err := openLogRuntime(directory, storage.DefaultOptions(), defaultRuntimePolicy())
	processLog.mu.Lock()
	if err == nil {
		processLog.runtime = rt
	}
	processLog.pending = nil
	attempt.runtime, attempt.err = rt, err
	processLog.mu.Unlock()
	close(attempt.done)
}
