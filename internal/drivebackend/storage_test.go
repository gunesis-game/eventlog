// docs/code/drivebackend.md#storage_testgo

package drivebackend_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/googletest"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/storage"
)

var (
	eventType   = fieldschema.TypeKey{PackagePath: "example.org/drive", Name: "Event"}
	channelType = fieldschema.TypeKey{PackagePath: "example.org/drive", Name: "Channel"}
	channelID   = identity.UUID{1}
)

type device struct {
	store *storage.Store
	log   *filesystem.Client
	state *filesystem.Client
}

func storeOptions() storage.Options {
	options := storage.DefaultOptions()
	options.SyncInterval = 20 * time.Millisecond
	return options
}

func stateFolder(t testing.TB) *filesystem.Client {
	t.Helper()
	backend, err := filesystem.NewOSBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, backend)
}

func (f *fixture) device(t testing.TB, email string, state *filesystem.Client, options storage.Options) (*device, error) {
	t.Helper()
	backend, err := f.open(email, "")
	if err != nil {
		return nil, err
	}
	log := serve(t, backend)
	store, err := storage.OpenFolders(state, log, options)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = store.Close() })
	return &device{store: store, log: log, state: state}, nil
}

func appendPayload(t testing.TB, d *device, event byte, payload string) {
	t.Helper()
	occurrence := storage.OccurrenceWrite{
		ChannelFields: map[string]interface{}{"region": fieldschema.Value{Type: "string", Value: "eu"}},
		EventID:       identity.UUID{event},
		EventType:     eventType,
		EventFields:   map[string]interface{}{"payload": fieldschema.Value{Type: "string", Value: payload}},
	}
	if err := d.store.AppendTransaction(storage.ChannelWrite{ID: channelID, Type: channelType}, []storage.OccurrenceWrite{occurrence}); err != nil {
		t.Fatalf("append %s: %v", payload, err)
	}
}

func payloads(t testing.TB, frames [][]byte) []string {
	t.Helper()
	marker := []byte(`"payload":{"type":"string","value":"`)
	var found []string
	for _, frame := range frames {
		rest := frame[bytes.Index(frame, marker)+len(marker):]
		found = append(found, string(rest[:bytes.IndexByte(rest, '"')]))
	}
	return found
}

func othersPayloads(t testing.TB, reader *device, writer identity.UUID) []string {
	t.Helper()
	var all []string
	for position := 0; ; {
		batch, frames, err := reader.store.DeviceOccurrences(writer, channelID, position, 4)
		if err != nil {
			t.Fatalf("read device %s: %v", writer, err)
		}
		if len(batch) == 0 {
			return all
		}
		all = append(all, payloads(t, frames)...)
		position += len(batch)
	}
}

func ownPayloads(t testing.TB, d *device) []string {
	t.Helper()
	var all []string
	for position := 0; ; {
		batch, frames, err := d.store.ReadOccurrences(channelID, position, 4)
		if err != nil {
			t.Fatal(err)
		}
		if len(batch) == 0 {
			return all
		}
		all = append(all, payloads(t, frames)...)
		position += len(batch)
	}
}

func sequence(prefix string, from, to int) []string {
	var out []string
	for i := from; i < to; i++ {
		out = append(out, fmt.Sprintf("%s%d", prefix, i))
	}
	return out
}

// WS-22, WS-06, WS-12, MD-01, MD-13, MD-14
func TestEventLogOnDrive(t *testing.T) {
	f := newFixture(t, googletest.Options{Latency: 5 * time.Millisecond})
	f.sharedLog()
	options := storeOptions()
	options.TargetSegmentSize = 1
	options.CompactionThreshold = 3
	ownerState, editorState := stateFolder(t), stateFolder(t)
	devices := map[string]*device{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for email, state := range map[string]*filesystem.Client{owner: ownerState, editor: editorState} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := f.device(t, email, state, options)
			if err != nil {
				t.Errorf("open %s: %v", email, err)
				return
			}
			mu.Lock()
			devices[email] = d
			mu.Unlock()
		}()
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}
	a, b := devices[owner], devices[editor]
	logA, errA := a.log.Read("log.json", 0, -1)
	logB, errB := b.log.Read("log.json", 0, -1)
	if errA != nil || errB != nil || !bytes.Equal(logA, logB) {
		t.Fatalf("log identities %s (%v) and %s (%v); two devices starting together must share one", logA, errA, logB, errB)
	}

	for i := range 3 {
		appendPayload(t, a, 10, fmt.Sprintf("a%d", i))
	}
	appendPayload(t, b, 20, "b0")
	for _, d := range []*device{a, b} {
		if err := d.store.Refresh(); err != nil {
			t.Fatal(err)
		}
	}
	if got := othersPayloads(t, b, a.store.Device()); !slices.Equal(got, sequence("a", 0, 3)) {
		t.Fatalf("b reads a = %v", got)
	}
	if got := othersPayloads(t, a, b.store.Device()); !slices.Equal(got, []string{"b0"}) {
		t.Fatalf("a reads b = %v", got)
	}

	for i := 3; i < 12; i++ {
		appendPayload(t, a, 10, fmt.Sprintf("a%d", i))
	}
	deviceFolder := f.find(owner, a.store.Device().String(), f.find(owner, "devices", f.mustOpen(owner).RootID())[0].ID)[0]
	segments := f.find(owner, "segments", deviceFolder.ID)[0]
	trashed, err := f.drive(owner).List(ctx, "'"+segments.ID+"' in parents and trashed = true", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(trashed) == 0 {
		t.Fatal("a never compacted: no segment went to the trash")
	}
	if got := othersPayloads(t, b, a.store.Device()); !slices.Equal(got, sequence("a", 0, 3)) {
		t.Fatalf("b before refreshing reads %v; trashed segments stay readable, so its earlier view holds", got)
	}
	if err := b.store.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got := othersPayloads(t, b, a.store.Device()); !slices.Equal(got, sequence("a", 0, 12)) {
		t.Fatalf("b reads a after compaction = %v", got)
	}

	device := a.store.Device()
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := f.device(t, owner, ownerState, options)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.store.Device() != device {
		t.Fatalf("restarted as device %s, want %s", restarted.store.Device(), device)
	}
	if got := ownPayloads(t, restarted); !slices.Equal(got, sequence("a", 0, 12)) {
		t.Fatalf("after restart a holds %v", got)
	}
	appendPayload(t, restarted, 10, "a12")
	if err := b.store.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got := othersPayloads(t, b, device); !slices.Equal(got, sequence("a", 0, 13)) {
		t.Fatalf("b reads a after its restart = %v", got)
	}
}

// WS-05, WP-01
func TestViewerDeviceOnDrive(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	f.sharedLog()
	writer, err := f.device(t, owner, stateFolder(t), storeOptions())
	if err != nil {
		t.Fatal(err)
	}
	appendPayload(t, writer, 10, "w0")
	viewerDevice, err := f.device(t, viewer, stateFolder(t), storeOptions())
	if err != nil {
		t.Fatalf("a Viewer's device does not open: %v", err)
	}
	if err := viewerDevice.store.WriteRefusal(); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("write refusal = %v, want fs.ErrPermission", err)
	}
	if got := othersPayloads(t, viewerDevice, writer.store.Device()); !slices.Equal(got, []string{"w0"}) {
		t.Fatalf("the Viewer reads %v", got)
	}
	entries, err := writer.log.List("devices")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(entries); !slices.Equal(got, []string{writer.store.Device().String() + "/"}) {
		t.Fatalf("devices = %v, want only the writer's: a Viewer creates no device folder", got)
	}
	if strings.Contains(fmt.Sprint(viewerDevice.store.Devices()), viewerDevice.store.Device().String()) {
		t.Fatal("the Viewer lists itself as a writing device")
	}
}
