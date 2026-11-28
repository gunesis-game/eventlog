package changeboard_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/changeboard"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/firebase"
	"github.com/gunesis-game/eventlog/internal/googleauth"
	"github.com/gunesis-game/eventlog/internal/googletest"
)

const (
	owner    = "owner@example.com"
	viewer   = "viewer@example.com"
	stranger = "stranger@example.com"
	logID    = "log1"
	board    = "eventlog/" + logID + "/devices"
	members  = "eventlog/" + logID + "/members"
)

var ctx = context.Background()

// clock is a controlled clock for the emulator, so tests can expire tokens.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fixture is an emulator with the owner and a viewer signed in, the viewer a
// member of the log, and the database client both use.
type fixture struct {
	emulator *googletest.Emulator
	database *firebase.Database
	owner    firebase.Session
	viewer   firebase.Session
}

func newFixture(t testing.TB, options googletest.Options) *fixture {
	t.Helper()
	e, err := googletest.New(t.TempDir(), options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	for _, account := range []string{owner, viewer, stranger} {
		e.AddTestUser(account)
	}
	e.InstallRules(owner)
	url, _ := e.Firebase()
	f := &fixture{emulator: e, database: firebase.NewDatabase(http.DefaultClient, url)}
	f.owner = signIn(t, e, owner)
	f.viewer = signIn(t, e, viewer)
	if err := f.database.Put(ctx, members, f.owner.IDToken, map[string]string{"owner@example,com": "writer", "viewer@example,com": "reader"}); err != nil {
		t.Fatal(err)
	}
	return f
}

// signIn signs an account in to Google and exchanges its ID token for a
// Firebase session, all through the emulator.
func signIn(t testing.TB, e *googletest.Emulator, email string) firebase.Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client.json")
	if err := e.WriteClientFile(path); err != nil {
		t.Fatal(err)
	}
	client, err := googleauth.ReadClientFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a := client.Authorize("http://127.0.0.1:8765", []string{googleauth.ScopeDrive, googleauth.ScopeOpenID, googleauth.ScopeEmail}, email)
	redirect, err := e.Browse(a.URL, email)
	if err != nil {
		t.Fatal(err)
	}
	code, err := a.Code(redirect)
	if err != nil {
		t.Fatal(err)
	}
	token, err := client.Exchange(ctx, http.DefaultClient, a, code)
	if err != nil {
		t.Fatal(err)
	}
	_, apiKey := e.Firebase()
	session, err := firebase.NewAuth(http.DefaultClient, apiKey, e.URL(), e.URL()).SignInWithGoogle(ctx, token.IDToken)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// source returns a change board Source reading as session.
func (f *fixture) source(session firebase.Session) *changeboard.Source {
	return changeboard.New(f.database, logID, func(context.Context) (string, error) { return session.IDToken, nil })
}

// serve starts a file-system server whose backend takes its change events
// from source, and returns a client of it.
func serve(t testing.TB, source filesystem.ChangeEventSource) *filesystem.Client {
	t.Helper()
	backend, err := filesystem.NewOSBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server, err := filesystem.Serve(filesystem.WithChangeEvents(backend, source))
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

// write puts the owner's board entry for device.
func (f *fixture) write(t testing.TB, device string, entry any) {
	t.Helper()
	if err := f.database.Put(ctx, board+"/"+f.owner.UID+"/"+device, f.owner.IDToken, entry); err != nil {
		t.Fatal(err)
	}
}

// expect reads the stream's next event and checks it.
func expect(t *testing.T, stream *filesystem.ChangeEventStream, want filesystem.ChangeEvent) {
	t.Helper()
	got, err := stream.Next()
	if err != nil || got != want {
		t.Fatalf("change event = %+v, %v; want %+v", got, err, want)
	}
}

// WS-15: the stream starts with the board's current entries, then carries
// each entry written while it is open, whether put whole or patched in under
// a device's parent; deleted and malformed entries yield no event.
func TestBoardStreamsCatchUpThenChanges(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	f.write(t, "d2", map[string]any{"path": "devices/d2/segments/0001", "size": 20})
	f.write(t, "d1", map[string]any{"path": "devices/d1/segments/0001", "size": 10})
	stream, err := serve(t, f.source(f.viewer)).ChangeEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	expect(t, stream, filesystem.ChangeEvent{Path: "devices/d1/segments/0001", Size: 10})
	expect(t, stream, filesystem.ChangeEvent{Path: "devices/d2/segments/0001", Size: 20})

	f.write(t, "d1", map[string]any{"path": "devices/d1/segments/0001", "size": 15})
	expect(t, stream, filesystem.ChangeEvent{Path: "devices/d1/segments/0001", Size: 15})

	if err := f.database.Patch(ctx, board+"/"+f.owner.UID, f.owner.IDToken, map[string]any{
		"d3": map[string]any{"path": "devices/d3/manifest", "size": 7},
	}); err != nil {
		t.Fatal(err)
	}
	expect(t, stream, filesystem.ChangeEvent{Path: "devices/d3/manifest", Size: 7})

	if err := f.database.Delete(ctx, board+"/"+f.owner.UID+"/d2", f.owner.IDToken); err != nil {
		t.Fatal(err)
	}
	f.write(t, "bad1", map[string]any{"path": "../outside", "size": 1})
	f.write(t, "bad2", map[string]any{"path": "devices/bad2/manifest", "size": -1})
	f.write(t, "bad3", map[string]any{"size": 1})
	f.write(t, "bad4", "not an entry")
	f.write(t, "d1", map[string]any{"path": "devices/d1/segments/0002", "size": 1})
	expect(t, stream, filesystem.ChangeEvent{Path: "devices/d1/segments/0002", Size: 1})
}

// WS-16: a database that refuses the stream, because it is switched off or
// the account is not a member, is reported to the file-system client as
// ErrChangeEventsUnavailable; a failed sign-in is reported as an error.
func TestBoardRefusedIsUnavailable(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	refused := func(source *changeboard.Source, cause string) {
		t.Helper()
		if _, err := source.ChangeEvents(ctx); !errors.Is(err, filesystem.ErrChangeEventsUnavailable) {
			t.Fatalf("%s: source = %v, want ErrChangeEventsUnavailable", cause, err)
		}
		if _, err := serve(t, source).ChangeEvents(ctx); !errors.Is(err, filesystem.ErrChangeEventsUnavailable) {
			t.Fatalf("%s: client = %v, want ErrChangeEventsUnavailable", cause, err)
		}
	}
	refused(f.source(signIn(t, f.emulator, stranger)), "not a member")
	f.emulator.SwitchOffDatabase()
	refused(f.source(f.viewer), "switched off")

	signInFailed := errors.New("sign-in failed")
	failing := changeboard.New(f.database, logID, func(context.Context) (string, error) { return "", signInFailed })
	if _, err := failing.ChangeEvents(ctx); !errors.Is(err, signInFailed) {
		t.Fatalf("failed sign-in = %v, want the sign-in error", err)
	}
}

// WS-16: the stream ends, and the client sees its end, when the ID token
// expires, when the database drops the connection, and when the rules stop
// allowing the read.
func TestBoardStreamEnds(t *testing.T) {
	c := &clock{now: time.Now()}
	f := newFixture(t, googletest.Options{Now: c.Now, KeepAlive: 20 * time.Millisecond})
	f.write(t, "d1", map[string]any{"path": "devices/d1/manifest", "size": 1})
	client := serve(t, f.source(f.viewer))

	open := func() *filesystem.ChangeEventStream {
		t.Helper()
		stream, err := client.ChangeEvents(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = stream.Close() })
		expect(t, stream, filesystem.ChangeEvent{Path: "devices/d1/manifest", Size: 1})
		return stream
	}
	ended := func(stream *filesystem.ChangeEventStream, cause string) {
		t.Helper()
		if got, err := stream.Next(); err == nil {
			t.Fatalf("after %s = %+v, want the stream to end", cause, got)
		}
	}

	stream := open()
	f.emulator.DropStreams()
	ended(stream, "dropped connection")

	stream = open()
	if err := f.database.Delete(ctx, members+"/viewer@example,com", f.owner.IDToken); err != nil {
		t.Fatal(err)
	}
	ended(stream, "membership removed")

	if err := f.database.Put(ctx, members+"/viewer@example,com", f.owner.IDToken, "reader"); err != nil {
		t.Fatal(err)
	}
	stream = open()
	c.Advance(2 * time.Hour)
	ended(stream, "token expiry")
}

// WS-16: cancelling the source's context closes its channel and the
// database stream.
func TestBoardStreamStopsOnCancel(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	streamCtx, cancel := context.WithCancel(ctx)
	events, err := f.source(f.viewer).ChangeEvents(streamCtx)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	for range events {
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.emulator.OpenStreams() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("open streams after cancel = %d, want 0", f.emulator.OpenStreams())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
