// docs/code/drivebackend.md#fixture_testgo

package drivebackend_test

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/drive"
	"github.com/gunesis-game/eventlog/internal/drivebackend"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/googleauth"
	"github.com/gunesis-game/eventlog/internal/googletest"
)

const (
	owner    = "owner@example.com"
	editor   = "editor@example.com"
	viewer   = "viewer@example.com"
	stranger = "stranger@example.com"
)

var ctx = context.Background()

type fixture struct {
	t        testing.TB
	emulator *googletest.Emulator
	clients  map[string]*drive.Client
}

func steppingClock() func() time.Time {
	var mu sync.Mutex
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(time.Millisecond)
		return now
	}
}

func newFixture(t testing.TB, options googletest.Options) *fixture {
	t.Helper()
	if options.Now == nil {
		options.Now = steppingClock()
	}
	e, err := googletest.New(t.TempDir(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	for _, account := range []string{owner, editor, viewer, stranger} {
		e.AddTestUser(account)
	}
	return &fixture{t: t, emulator: e, clients: map[string]*drive.Client{}}
}

func (f *fixture) drive(email string) *drive.Client {
	f.t.Helper()
	if client, ok := f.clients[email]; ok {
		return client
	}
	path := filepath.Join(f.t.TempDir(), "client.json")
	if err := f.emulator.WriteClientFile(path); err != nil {
		f.t.Fatal(err)
	}
	client, err := googleauth.ReadClientFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	a := client.Authorize("http://127.0.0.1:8765", []string{googleauth.ScopeDrive}, email)
	redirect, err := f.emulator.Browse(a.URL, email)
	if err != nil {
		f.t.Fatal(err)
	}
	code, err := a.Code(redirect)
	if err != nil {
		f.t.Fatal(err)
	}
	token, err := client.Exchange(ctx, http.DefaultClient, a, code)
	if err != nil {
		f.t.Fatal(err)
	}
	d := drive.New(http.DefaultClient, f.emulator.URL(), func(context.Context) (string, error) { return token.AccessToken, nil })
	f.clients[email] = d
	return d
}

func (f *fixture) open(email, cacheFile string) (*drivebackend.Backend, error) {
	return drivebackend.Open(ctx, f.drive(email), drivebackend.Options{Owner: owner, Account: email, CacheFile: cacheFile})
}

func (f *fixture) mustOpen(email string) *drivebackend.Backend {
	f.t.Helper()
	b, err := f.open(email, "")
	if err != nil {
		f.t.Fatalf("open as %s: %v", email, err)
	}
	return b
}

func (f *fixture) share(b *drivebackend.Backend, email, role string) {
	f.t.Helper()
	if err := f.emulator.Share(b.RootID(), email, role); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) sharedLog() (ownerBackend, editorBackend, viewerBackend *drivebackend.Backend) {
	f.t.Helper()
	ownerBackend = f.mustOpen(owner)
	f.share(ownerBackend, editor, "writer")
	f.share(ownerBackend, viewer, "reader")
	return ownerBackend, f.mustOpen(editor), f.mustOpen(viewer)
}

func serve(t testing.TB, backend filesystem.Backend) *filesystem.Client {
	t.Helper()
	server, err := filesystem.Serve(backend)
	if err != nil {
		t.Fatal(err)
	}
	client := filesystem.NewClient(server.URL(), server.Token())
	t.Cleanup(func() {
		client.Close()
		_ = server.Close()
	})
	return client
}

func (f *fixture) find(email, name, parent string) []drive.File {
	f.t.Helper()
	files, err := f.drive(email).List(ctx, "name = '"+name+"' and '"+parent+"' in parents", "createdTime")
	if err != nil {
		f.t.Fatal(err)
	}
	return files
}
