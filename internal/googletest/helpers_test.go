// docs/code/googletest.md#helpers_testgo

package googletest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/drive"
	"github.com/gunesis-game/eventlog/internal/firebase"
	"github.com/gunesis-game/eventlog/internal/googleauth"
)

const (
	owner    = "owner@example.com"
	editor   = "editor@example.com"
	viewer   = "viewer@example.com"
	stranger = "stranger@example.com"
	loopback = "http://127.0.0.1:8765"
)

var ctx = context.Background()

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock {
	return &testClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func startEmulator(t *testing.T, dir string, options Options) *Emulator {
	t.Helper()
	e, err := New(dir, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = e.Close()
	})
	return e
}

func emulatedClient(t *testing.T, e *Emulator) googleauth.Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "oauth-client.json")
	if err := e.WriteClientFile(path); err != nil {
		t.Fatal(err)
	}
	client, err := googleauth.ReadClientFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

var allScopes = []string{googleauth.ScopeDrive, googleauth.ScopeOpenID, googleauth.ScopeEmail}

func signIn(t *testing.T, e *Emulator, email string, scopes ...string) googleauth.Token {
	t.Helper()
	client := emulatedClient(t, e)
	a := client.Authorize(loopback, scopes, email)
	redirect, err := e.Browse(a.URL, email)
	if err != nil {
		t.Fatal(err)
	}
	code, err := a.Code(redirect)
	if err != nil {
		t.Fatalf("sign-in of %s: %v", email, err)
	}
	token, err := client.Exchange(ctx, http.DefaultClient, a, code)
	if err != nil {
		t.Fatalf("code exchange for %s: %v", email, err)
	}
	return token
}

func driveWith(e *Emulator, accessToken string) *drive.Client {
	return drive.New(http.DefaultClient, e.URL(), func(context.Context) (string, error) { return accessToken, nil })
}

func driveAs(t *testing.T, e *Emulator, email string) *drive.Client {
	t.Helper()
	return driveWith(e, signIn(t, e, email, googleauth.ScopeDrive).AccessToken)
}

func sharedFolder(t *testing.T, e *Emulator) (ownerDrive, editorDrive, viewerDrive *drive.Client, folder string) {
	t.Helper()
	for _, account := range []string{owner, editor, viewer} {
		e.AddTestUser(account)
	}
	ownerDrive, editorDrive, viewerDrive = driveAs(t, e, owner), driveAs(t, e, editor), driveAs(t, e, viewer)
	created, err := ownerDrive.CreateFolder(ctx, "eventlog", "root", map[string]string{"eventlog": "root"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Share(created.ID, editor, roleWriter); err != nil {
		t.Fatal(err)
	}
	if err := e.Share(created.ID, viewer, roleReader); err != nil {
		t.Fatal(err)
	}
	return ownerDrive, editorDrive, viewerDrive, created.ID
}

func mustCreate(t *testing.T, d *drive.Client, name, parent string, content []byte) string {
	t.Helper()
	f, err := d.Create(ctx, name, parent, content)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	return f.ID
}

func names(files []drive.File) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

func expectDriveError(t *testing.T, what string, err error, status int, reason string) {
	t.Helper()
	var driveErr *drive.Error
	if !errors.As(err, &driveErr) || driveErr.Status != status || driveErr.Reason != reason {
		t.Fatalf("%s: %v, want %d %s", what, err, status, reason)
	}
}

func tokenRequest(t *testing.T, e *Emulator, form url.Values) (int, map[string]any) {
	t.Helper()
	response, err := http.PostForm(e.URL()+"/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(response.Body).Decode(&body)
	return response.StatusCode, body
}

func firebaseAs(t *testing.T, e *Emulator, email string) (*firebase.Auth, firebase.Session) {
	t.Helper()
	_, apiKey := e.Firebase()
	auth := firebase.NewAuth(http.DefaultClient, apiKey, e.URL(), e.URL())
	session, err := auth.SignInWithGoogle(ctx, signIn(t, e, email, allScopes...).IDToken)
	if err != nil {
		t.Fatalf("Firebase sign-in of %s: %v", email, err)
	}
	return auth, session
}

func databaseOf(e *Emulator) *firebase.Database {
	databaseURL, _ := e.Firebase()
	return firebase.NewDatabase(http.DefaultClient, databaseURL)
}

func expectDatabaseError(t *testing.T, what string, err error, status int) {
	t.Helper()
	var dbErr *firebase.DatabaseError
	if !errors.As(err, &dbErr) || dbErr.Status != status {
		t.Fatalf("%s: %v, want status %d", what, err, status)
	}
}

func claimsOf(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", token)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	_ = json.Unmarshal(raw, &claims)
	return claims
}

func jsonOf(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
