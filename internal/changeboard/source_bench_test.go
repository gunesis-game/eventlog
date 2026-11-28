package changeboard_test

import (
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/googletest"
)

// B-WS01: one board entry written by the owner reaches another device's
// file-system client as a change event, through the emulated database, the
// change board Source, the file-system server, and the client. Checks each
// event and fails rather than hangs. Reports the Google calls and bytes per
// operation (docs/project/benchmarks.md); no numeric targets are approved
// (D-040).
func BenchmarkBoardChangeEvent(b *testing.B) {
	f := newFixture(b, googletest.Options{})
	stream, err := serve(b, f.source(f.viewer)).ChangeEvents(ctx)
	if err != nil {
		b.Fatal(err)
	}
	type result struct {
		event filesystem.ChangeEvent
		err   error
	}
	results := make(chan result)
	go func() {
		for {
			event, err := stream.Next()
			results <- result{event, err}
			if err != nil {
				return
			}
		}
	}()
	b.Cleanup(func() { _ = stream.Close() })

	f.emulator.ResetStats()
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		n++
		want := filesystem.ChangeEvent{Path: "devices/d1/segments/0001", Size: int64(n)}
		f.write(b, "d1", want)
		select {
		case got := <-results:
			if got.err != nil || got.event != want {
				b.Fatalf("change event = %+v, %v; want %+v", got.event, got.err, want)
			}
		case <-time.After(10 * time.Second):
			b.Fatal("no change event within 10s")
		}
	}
	var calls, bytes int64
	for _, account := range f.emulator.Stats() {
		for _, call := range account {
			calls += int64(call.Requests)
			bytes += call.RequestBytes + call.ResponseBytes
		}
	}
	if n > 0 {
		b.ReportMetric(float64(calls)/float64(n), "google-calls/op")
		b.ReportMetric(float64(bytes)/float64(n), "google-bytes/op")
	}
}
