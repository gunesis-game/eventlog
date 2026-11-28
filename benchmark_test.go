// docs/code/eventlog.md#benchmark_testgo

package eventlog

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/identity"
	"github.com/gunesis-game/eventlog/internal/storage"
)

const benchmarkWait = time.Minute

func openBenchmarkRuntime(b *testing.B) *logRuntime {
	b.Helper()
	dir := b.TempDir()
	rt, err := openLogRuntime(dir, storage.DefaultOptions(), defaultRuntimePolicy())
	if err != nil {
		b.Fatal(err)
	}
	runtimeDirectories.Store(rt, dir)
	b.Cleanup(func() {
		_ = rt.close()
	})
	return rt
}

func receiveAmount(b *testing.B, channel *Orders, amount int64) {
	b.Helper()
	select {
	case event, ok := <-channel.Notifications():
		if !ok {
			b.Fatal("notification stream closed")
		}
		placed, isPlaced := event.(*OrderPlaced)
		if !isPlaced || placed.Amount != amount {
			b.Fatalf("notification %#v, want *OrderPlaced with amount %d", event, amount)
		}
	case <-time.After(benchmarkWait):
		b.Fatalf("timed out waiting for the notification with amount %d", amount)
	}
}

func writeBenchmarkHistory(b *testing.B, dir string, size int) {
	b.Helper()
	setup, err := storage.Open(dir, storage.DefaultOptions())
	if err != nil {
		b.Fatal(err)
	}
	schema, _ := resolveSchema(&OrderPlaced{})
	channelSchema, _ := resolveSchema(&Orders{})
	channelID, _ := identity.Derive(identity.ChannelDomain, channelSchema.Descriptor(), identity.UUID(testUUID(1)))
	orderID := identity.UUID(testUUID(2))
	eventID, _ := identity.Derive(identity.EventDomain, schema.Descriptor(), orderID)
	channel := storage.ChannelWrite{ID: channelID, Type: channelSchema.Key()}
	channelFields := map[string]interface{}{"ID": fieldschema.Value{Type: "uuid", Value: identity.UUID(testUUID(1)).String()}, "Region": fieldschema.Value{Type: "string", Value: "eu"}}
	for i := 0; i < size; i++ {
		occurrence := storage.OccurrenceWrite{ChannelFields: channelFields, EventID: eventID, EventType: schema.Key(), EventFields: map[string]interface{}{
			"ID": fieldschema.Value{Type: "uuid", Value: orderID.String()}, "Amount": fieldschema.Value{Type: "int64", Value: fmt.Sprint(i)},
			"Status": fieldschema.Value{Type: "string", Value: "placed"}, "Note": fieldschema.Value{Type: "null"},
		}}
		if err := setup.AppendTransaction(channel, []storage.OccurrenceWrite{occurrence}); err != nil {
			b.Fatal(err)
		}
	}
	if err := setup.Close(); err != nil {
		b.Fatal(err)
	}
}

// B-R01
func BenchmarkReplayDelivery(b *testing.B) {
	const history = 1000
	dir := b.TempDir()
	writeBenchmarkHistory(b, dir, history)
	b.ReportAllocs()
	for b.Loop() {
		rt, err := openLogRuntime(dir, storage.DefaultOptions(), defaultRuntimePolicy())
		if err != nil {
			b.Fatal(err)
		}
		_, ordersChannel, err := prepareInRuntime[*OrderPlaced, *Orders](b.Context(), rt, placedFactory(testUUID(2)), ordersFactory(testUUID(1)))
		if err != nil {
			b.Fatal(err)
		}
		for i := 0; i < history; i++ {
			receiveAmount(b, ordersChannel, int64(i))
		}
		_ = rt.close()
	}
}

// B-L01
func BenchmarkAppendEvent(b *testing.B) {
	const perOperation = 64
	rt := openBenchmarkRuntime(b)
	event, channel, err := prepareInRuntime[*OrderPlaced, *Orders](b.Context(), rt, placedFactory(testUUID(2)), ordersFactory(testUUID(1)))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var amount int64
	for b.Loop() {
		for i := 0; i < perOperation; i++ {
			amount++
			setAmount(event, amount)
		}
		waitStoreCommitted(b, rt, channel.id(), uint64(amount))
	}
}

func waitStoreCommitted(b *testing.B, rt *logRuntime, channelID identity.UUID, want uint64) {
	b.Helper()
	timeout := time.After(benchmarkWait)
	for {
		changed := rt.store.Changed()
		if rt.store.Committed(channelID) >= want {
			return
		}
		select {
		case <-changed:
		case <-timeout:
			b.Fatalf("committed %d occurrences, want %d", rt.store.Committed(channelID), want)
		}
	}
}

// B-N01
func BenchmarkNotificationDelivery(b *testing.B) {
	rt := openBenchmarkRuntime(b)
	event, channel, err := prepareInRuntime[*OrderPlaced, *Orders](b.Context(), rt, placedFactory(testUUID(2)), ordersFactory(testUUID(1)))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var amount int64
	for b.Loop() {
		amount++
		setAmount(event, amount)
		receiveAmount(b, channel, amount)
	}
}

// B-RT03
func BenchmarkConcurrentPrepare(b *testing.B) {
	const callers = 8
	rt := openBenchmarkRuntime(b)
	events := make([]*OrderPlaced, callers)
	channels := make([]*Orders, callers)
	errs := make([]error, callers)
	var first []*OrderPlaced
	b.ReportAllocs()
	for b.Loop() {
		var wg sync.WaitGroup
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go prepareBenchmarkCaller(b, rt, i, &wg, events, channels, errs)
		}
		wg.Wait()
		for i := 0; i < callers; i++ {
			if errs[i] != nil {
				b.Fatal(errs[i])
			}
			if channels[i] != channels[0] {
				b.Fatal("concurrent preparations of one logical Channel returned different Channels")
			}
		}
		if first == nil {
			first = append([]*OrderPlaced(nil), events...)
		}
		for i := 0; i < callers; i++ {
			if events[i] != first[i] {
				b.Fatalf("caller %d: repeated preparation returned a new live Event", i)
			}
		}
	}
}

func prepareBenchmarkCaller(b *testing.B, rt *logRuntime, i int, wg *sync.WaitGroup, events []*OrderPlaced, channels []*Orders, errs []error) {
	defer wg.Done()
	events[i], channels[i], errs[i] = prepareInRuntime[*OrderPlaced, *Orders](b.Context(), rt, placedFactory(testUUID(byte(10+i))), ordersFactory(testUUID(1)))
}
