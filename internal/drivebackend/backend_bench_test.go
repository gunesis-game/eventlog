// docs/code/drivebackend.md#backend_bench_testgo

package drivebackend_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/gunesis-game/eventlog/internal/googletest"
)

// B-WS02
func BenchmarkDriveAppend(b *testing.B) {
	f := newFixture(b, googletest.Options{})
	c := serve(b, f.mustOpen(owner))
	if err := c.MakeDirectory("devices/d1/segments"); err != nil {
		b.Fatal(err)
	}
	if err := c.CreateExclusive("devices/d1/segments/0001"); err != nil {
		b.Fatal(err)
	}
	record := bytes.Repeat([]byte("x"), 128)
	f.emulator.ResetStats()
	b.ReportAllocs()
	b.SetBytes(int64(len(record)))
	var size int64
	n := 0
	for b.Loop() {
		n++
		got, err := c.Append("devices/d1/segments/0001", record)
		if err != nil {
			b.Fatal(err)
		}
		size += int64(len(record))
		if got != size {
			b.Fatalf("append returned size %d, want %d", got, size)
		}
	}
	data, err := c.Read("devices/d1/segments/0001", 0, -1)
	if err != nil || int64(len(data)) != size {
		b.Fatalf("segment holds %d bytes, %v; want %d", len(data), err, size)
	}
	var calls, transferred int64
	for _, account := range f.emulator.Stats() {
		for _, call := range account {
			calls += int64(call.Requests)
			transferred += call.RequestBytes + call.ResponseBytes
		}
	}
	if n > 0 {
		b.ReportMetric(float64(calls)/float64(n), "google-calls/op")
		b.ReportMetric(float64(transferred)/float64(n), "google-bytes/op")
	}
}


// B-WS03
func BenchmarkDriveCreateExclusive(b *testing.B) {
	f := newFixture(b, googletest.Options{})
	c := serve(b, f.mustOpen(owner))
	if err := c.MakeDirectory("devices/d1"); err != nil {
		b.Fatal(err)
	}
	f.emulator.ResetStats()
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		n++
		if err := c.CreateExclusive(fmt.Sprintf("devices/d1/%08d", n)); err != nil {
			b.Fatal(err)
		}
	}
	var calls, listCalls, transferred int64
	for _, account := range f.emulator.Stats() {
		for method, call := range account {
			calls += int64(call.Requests)
			transferred += call.RequestBytes + call.ResponseBytes
			if method == "drive.files.list" {
				listCalls += int64(call.Requests)
			}
		}
	}
	if n > 0 {
		b.ReportMetric(float64(calls)/float64(n), "google-calls/op")
		b.ReportMetric(float64(listCalls)/float64(n), "google-list-calls/op")
		b.ReportMetric(float64(transferred)/float64(n), "google-bytes/op")
	}
	entries, err := c.List("devices/d1")
	if err != nil || len(entries) != n {
		b.Fatalf("created %d files, list has %d, %v", n, len(entries), err)
	}
}
