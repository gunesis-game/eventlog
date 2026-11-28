// docs/code/storage.md#store_bench_testgo

package storage

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gunesis-game/eventlog/internal/fieldschema"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/identity"
)

func benchmarkOccurrence(payload string) OccurrenceWrite {
	return OccurrenceWrite{ChannelFields: map[string]interface{}{}, EventID: identity.UUID(testUUID(2)), EventType: testEventType, EventFields: map[string]interface{}{"payload": fieldschema.Value{Type: "string", Value: payload}}}
}

func benchmarkHistory(b *testing.B, dir string, size int) identity.UUID {
	b.Helper()
	s, err := Open(dir, DefaultOptions())
	if err != nil {
		b.Fatal(err)
	}
	channel := ChannelWrite{ID: identity.UUID(testUUID(1)), Type: testChannelType}
	for i := 0; i < size; i++ {
		if err := s.AppendTransaction(channel, []OccurrenceWrite{benchmarkOccurrence(fmt.Sprint(i))}); err != nil {
			b.Fatal(err)
		}
	}
	device := s.Device()
	if err := s.Close(); err != nil {
		b.Fatal(err)
	}
	return device
}

// B-T01
func BenchmarkCommitSingleTransaction(b *testing.B) {
	s, err := Open(b.TempDir(), DefaultOptions())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	channel := ChannelWrite{ID: identity.UUID(testUUID(1)), Type: testChannelType}
	occurrences := []OccurrenceWrite{benchmarkOccurrence(strings.Repeat("x", 1024))}
	b.ReportAllocs()
	b.SetBytes(1024)
	var commits uint64
	for b.Loop() {
		if err := s.AppendTransaction(channel, occurrences); err != nil {
			b.Fatal(err)
		}
		commits++
	}
	if got := s.Committed(channel.ID); got != commits {
		b.Fatalf("committed %d occurrences, want %d", got, commits)
	}
}

// B-M01
func BenchmarkLoadMetadata(b *testing.B) {
	const size = 1000
	dir := b.TempDir()
	device := benchmarkHistory(b, dir, size)
	backend, err := filesystem.NewOSBackend(filepath.Join(dir, localLogDir, filepath.FromSlash(deviceLogDir(device))))
	if err != nil {
		b.Fatal(err)
	}
	server, err := filesystem.Serve(backend)
	if err != nil {
		b.Fatal(err)
	}
	defer server.Close()
	files := filesystem.NewClient(server.URL(), server.Token())
	defer files.Close()
	b.ReportAllocs()
	for b.Loop() {
		m, err := readManifest(files)
		if err != nil {
			b.Fatal(err)
		}
		raw, err := files.Read(indexFileName, 0, -1)
		if err != nil {
			b.Fatal(err)
		}
		var index indexFile
		if err := json.Unmarshal(raw, &index); err != nil {
			b.Fatal(err)
		}
		if index.Generation != m.Generation || len(index.Entries) != size {
			b.Fatalf("index generation %d with %d entries, want generation %d with %d", index.Generation, len(index.Entries), m.Generation, size)
		}
	}
}

func BenchmarkRecoverHistory(b *testing.B) {
	for _, size := range []int{1000, 10000} {
		b.Run(fmt.Sprintf("events=%d", size), func(b *testing.B) {
			dir := b.TempDir()
			benchmarkHistory(b, dir, size)
			channelID := identity.UUID(testUUID(1))
			b.ReportAllocs()
			for b.Loop() {
				recovered, err := Open(dir, DefaultOptions())
				if err != nil {
					b.Fatal(err)
				}
				if got := recovered.Committed(channelID); got != uint64(size) {
					b.Fatalf("recovered %d occurrences, want %d", got, size)
				}
				_ = recovered.Close()
			}
		})
	}
}
