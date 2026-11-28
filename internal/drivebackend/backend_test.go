// docs/code/drivebackend.md#backend_testgo

package drivebackend_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gunesis-game/eventlog/internal/drive"
	"github.com/gunesis-game/eventlog/internal/drivebackend"
	"github.com/gunesis-game/eventlog/internal/filesystem"
	"github.com/gunesis-game/eventlog/internal/googletest"
)

func expectError(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s = %v, want %v", what, err, want)
	}
}

func names(entries []filesystem.Entry) []string {
	var listed []string
	for _, entry := range entries {
		name := entry.Name
		if entry.Dir {
			name += "/"
		}
		listed = append(listed, name)
	}
	slices.Sort(listed)
	return listed
}

// WS-04, WS-06
func TestRootFolderFoundByTagAndOwner(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	for _, account := range []string{editor, stranger} {
		_, err := f.open(account, "")
		expectError(t, account+" before the owner created the folder", err, drivebackend.ErrNotShared)
	}
	if _, err := f.drive(editor).CreateFolder(ctx, "eventlog", "root", map[string]string{"eventlog": "root"}); err != nil {
		t.Fatal(err)
	}
	first := f.mustOpen(owner)
	if again := f.mustOpen(owner); again.RootID() != first.RootID() {
		t.Fatalf("owner found %s, then %s", first.RootID(), again.RootID())
	}
	if _, err := f.drive(owner).CreateFolder(ctx, "eventlog", "root", map[string]string{"eventlog": "root"}); err != nil {
		t.Fatal(err)
	}
	if later := f.mustOpen(owner); later.RootID() != first.RootID() {
		t.Fatalf("a later duplicate %s won over the oldest %s", later.RootID(), first.RootID())
	}
	_, err := f.open(editor, "")
	expectError(t, "editor before sharing, with its own tagged folder", err, drivebackend.ErrNotShared)

	f.share(first, editor, "writer")
	cache := filepath.Join(t.TempDir(), "device", "drive.json")
	found, err := f.open(editor, cache)
	if err != nil || found.RootID() != first.RootID() {
		t.Fatalf("editor after sharing = %v, %v; want %s", found, err, first.RootID())
	}
	f.emulator.ResetStats()
	cached, err := f.open(editor, cache)
	if err != nil || cached.RootID() != first.RootID() {
		t.Fatalf("editor from the cache = %v, %v", cached, err)
	}
	if calls := f.emulator.Stats()[editor]; calls["drive.files.list"].Requests != 0 || calls["drive.files.get"].Requests != 1 {
		t.Fatalf("calls with a cached folder = %+v, want one get and no search", calls)
	}
	_, err = f.open(stranger, "")
	expectError(t, "stranger", err, drivebackend.ErrNotShared)
}

// WS-21
func TestFileContractOnDrive(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	ownerBackend, editorBackend, _ := f.sharedLog()
	c := serve(t, ownerBackend)
	other := serve(t, editorBackend)

	if err := c.MakeDirectory("devices/d1/segments"); err != nil {
		t.Fatal(err)
	}
	if err := c.MakeDirectory("devices/d1"); err != nil {
		t.Fatalf("make an existing folder: %v", err)
	}
	if err := c.CreateExclusive("devices/d1/segments/0001"); err != nil {
		t.Fatal(err)
	}
	expectError(t, "second exclusive create", c.CreateExclusive("devices/d1/segments/0001"), fs.ErrExist)
	for i, part := range []string{"part0", "part1x"} {
		want := []int64{5, 11}[i]
		size, err := c.Append("devices/d1/segments/0001", []byte(part))
		if err != nil || size != want {
			t.Fatalf("append %d = %d, %v; want %d", i, size, err, want)
		}
	}
	if err := c.Sync("devices/d1/segments/0001"); err != nil {
		t.Fatal(err)
	}
	for _, reader := range []*filesystem.Client{c, other} {
		if data, err := reader.Read("devices/d1/segments/0001", 0, -1); err != nil || string(data) != "part0part1x" {
			t.Fatalf("whole read = %q, %v", data, err)
		}
		if data, err := reader.Read("devices/d1/segments/0001", 5, 5); err != nil || string(data) != "part1" {
			t.Fatalf("ranged read = %q, %v", data, err)
		}
		if _, err := reader.Read("devices/d1/segments/0001", 8, 10); err == nil {
			t.Fatal("a read past the end succeeded")
		}
	}
	if err := c.Truncate("devices/d1/segments/0001", 5); err != nil {
		t.Fatal(err)
	}
	if data, err := other.Read("devices/d1/segments/0001", 0, -1); err != nil || string(data) != "part0" {
		t.Fatalf("after truncate = %q, %v", data, err)
	}

	if err := c.Replace("devices/d1/manifest.json", []byte("v1")); err != nil {
		t.Fatal(err)
	}
	manifest := f.find(owner, "manifest.json", f.find(owner, "d1", f.find(owner, "devices", ownerBackend.RootID())[0].ID)[0].ID)
	if err := c.Replace("devices/d1/manifest.json", []byte("v2")); err != nil {
		t.Fatal(err)
	}
	if data, err := other.Read("devices/d1/manifest.json", 0, -1); err != nil || string(data) != "v2" {
		t.Fatalf("after replace = %q, %v", data, err)
	}
	if again := f.find(owner, "manifest.json", manifest[0].Parents[0]); len(again) != 1 || again[0].ID != manifest[0].ID {
		t.Fatalf("replace made %d files, want the same one", len(again))
	}

	if err := c.Replace("devices/d1/segments/0002.tmp", []byte("compacted")); err != nil {
		t.Fatal(err)
	}
	if err := c.Rename("devices/d1/segments/0002.tmp", "devices/d1/segments/0002"); err != nil {
		t.Fatal(err)
	}
	expectError(t, "read the renamed source", func() error { _, err := c.Read("devices/d1/segments/0002.tmp", 0, -1); return err }(), fs.ErrNotExist)
	if err := c.Replace("devices/d1/segments/0003.tmp", []byte("newer")); err != nil {
		t.Fatal(err)
	}
	targetBefore, err := other.Read("devices/d1/segments/0002", 0, -1)
	if err != nil || string(targetBefore) != "compacted" {
		t.Fatalf("target before = %q, %v", targetBefore, err)
	}
	if err := c.Rename("devices/d1/segments/0003.tmp", "devices/d1/segments/0002"); err != nil {
		t.Fatalf("rename over an existing target: %v", err)
	}
	if data, err := other.Read("devices/d1/segments/0002", 0, -1); err != nil || string(data) != "newer" {
		t.Fatalf("an earlier reader of the target reads %q, %v; want the new content under the same file", data, err)
	}
	expectError(t, "read the replaced source", func() error { _, err := c.Read("devices/d1/segments/0003.tmp", 0, -1); return err }(), fs.ErrNotExist)

	entries, err := other.List("devices/d1/segments")
	if got := names(entries); err != nil || !slices.Equal(got, []string{"0001", "0002"}) {
		t.Fatalf("list = %v, %v", got, err)
	}
	if entries, err := other.List("devices/d1"); err != nil || !slices.Equal(names(entries), []string{"manifest.json", "segments/"}) {
		t.Fatalf("list folders = %v, %v", names(entries), err)
	}
	if err := c.Remove("devices/d1/segments/0001"); err != nil {
		t.Fatal(err)
	}
	expectError(t, "remove twice", c.Remove("devices/d1/segments/0001"), fs.ErrNotExist)
	expectError(t, "read a missing file", func() error { _, err := other.Read("devices/d1/missing", 0, -1); return err }(), fs.ErrNotExist)
	expectError(t, "append to a missing file", func() error { _, err := c.Append("devices/d1/missing", []byte("x")); return err }(), fs.ErrNotExist)
	expectError(t, "list a missing folder", func() error { _, err := c.List("devices/none"); return err }(), fs.ErrNotExist)
	if err := c.Lock("lock"); err == nil {
		t.Fatal("a lock on the Drive log folder succeeded; locks live in the device state directory")
	}
}

// WS-06, D-077
func TestDuplicateNamesOldestWins(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	ownerBackend, _, _ := f.sharedLog()
	raw := f.drive(owner)
	if _, err := raw.Create(ctx, "log.json", ownerBackend.RootID(), []byte("first")); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Create(ctx, "log.json", ownerBackend.RootID(), []byte("second")); err != nil {
		t.Fatal(err)
	}
	c := serve(t, ownerBackend)
	if data, err := c.Read("log.json", 0, -1); err != nil || string(data) != "first" {
		t.Fatalf("read a duplicated name = %q, %v; want the oldest", data, err)
	}
	if entries, err := c.List(""); err != nil || !slices.Equal(names(entries), []string{"log.json"}) {
		t.Fatalf("list = %v, %v; want one entry per name", names(entries), err)
	}
	expectError(t, "exclusive create of a duplicated name", c.CreateExclusive("log.json"), fs.ErrExist)
}

// WS-06, D-077
func TestCreateReconciliationBounded(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	backend := f.mustOpen(owner)
	c := serve(t, backend)
	f.emulator.ResetStats()
	data := []byte("identity")
	if err := c.Replace("identity.json", data); err != nil {
		t.Fatal(err)
	}
	calls := f.emulator.Stats()[owner]["drive.files.list"].Requests
	if calls != 3 {
		t.Fatalf("create made %d list calls, want 3 (precheck, initial reconciliation, one bounded recheck)", calls)
	}
	got, err := c.Read("identity.json", 0, -1)
	if err != nil || !slices.Equal(got, data) {
		t.Fatalf("read created identity = %q, %v; want %q", got, err, data)
	}
	if files := f.find(owner, "identity.json", backend.RootID()); len(slices.DeleteFunc(files, func(file drive.File) bool { return file.Trashed })) != 1 {
		t.Fatalf("got %d live identity files, want 1", len(files))
	}
}

// WS-06, D-077
func TestRacingFolderCreatesKeepOneFolder(t *testing.T) {
	f := newFixture(t, googletest.Options{Latency: 5 * time.Millisecond})
	_, editorBackend, _ := f.sharedLog()
	ownerBackend := f.mustOpen(owner)
	clients := map[string]*filesystem.Client{owner: serve(t, ownerBackend), editor: serve(t, editorBackend)}
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.MakeDirectory("devices"); err != nil {
				t.Errorf("make devices folder: %v", err)
			}
		}()
	}
	wg.Wait()

	results := make(chan error, len(clients))
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- c.CreateExclusive("devices/probe")
		}()
	}
	wg.Wait()
	close(results)
	created, exists := 0, 0
	for err := range results {
		switch {
		case err == nil:
			created++
		case errors.Is(err, fs.ErrExist):
			exists++
		default:
			t.Fatalf("create probe: %v", err)
		}
	}
	if created != 1 || exists != 1 {
		t.Fatalf("create results = %d success, %d already exists; both clients must resolve one shared devices folder", created, exists)
	}
}

// WS-06, D-077
func TestRacingCreatesKeepOneFile(t *testing.T) {
	f := newFixture(t, googletest.Options{Latency: 15 * time.Millisecond})
	_, editorBackend, _ := f.sharedLog()
	ownerBackend := f.mustOpen(owner)
	clients := map[string]*filesystem.Client{owner: serve(t, ownerBackend), editor: serve(t, editorBackend)}
	for round := range 3 {
		name := fmt.Sprintf("identity-%d.json", round)
		results := map[string]error{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for account, c := range clients {
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := c.Replace(name, []byte(account))
				mu.Lock()
				results[account] = err
				mu.Unlock()
			}()
		}
		wg.Wait()
		var winners []string
		for account, err := range results {
			switch {
			case err == nil:
				winners = append(winners, account)
			case !errors.Is(err, fs.ErrExist):
				t.Fatalf("%s: replace = %v", account, err)
			}
		}
		if len(winners) == 0 {
			t.Fatalf("round %d: no create won", round)
		}
		var contents []string
		for _, c := range clients {
			data, err := c.Read(name, 0, -1)
			if err != nil {
				t.Fatal(err)
			}
			contents = append(contents, string(data))
		}
		if contents[0] != contents[1] || !slices.Contains(winners, contents[0]) {
			t.Fatalf("round %d: devices read %v, winners %v", round, contents, winners)
		}
		if files := f.find(owner, name, ownerBackend.RootID()); len(slices.DeleteFunc(files, func(file drive.File) bool { return file.Trashed })) != 1 {
			t.Fatalf("round %d: %d untrashed files named %s, want 1", round, len(files), name)
		}
	}
}

// WS-07, D-069
func TestOwnershipHandover(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	ownerBackend, editorBackend, _ := f.sharedLog()
	c := serve(t, editorBackend)
	if err := c.MakeDirectory("devices/e"); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateExclusive("devices/e/0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Append("devices/e/0001", []byte("by editor")); err != nil {
		t.Fatal(err)
	}
	devices := f.find(owner, "devices", ownerBackend.RootID())[0]
	folder := f.find(owner, "e", devices.ID)[0]
	file := f.find(owner, "0001", folder.ID)[0]
	for _, created := range []drive.File{devices, folder, file} {
		if created.Owners[0].EmailAddress != editor {
			t.Fatalf("%s owned by %s before acceptance, want the creating editor", created.Name, created.Owners[0].EmailAddress)
		}
		if !pendingFor(t, f, created.ID, owner) {
			t.Fatalf("%s carries no ownership offer to the owner", created.Name)
		}
	}

	f.mustOpen(owner)
	for _, created := range []drive.File{devices, folder, file} {
		after, err := f.drive(owner).Get(ctx, created.ID)
		if err != nil || after.Owners[0].EmailAddress != owner {
			t.Fatalf("%s after the owner's start = %+v, %v; want owned by the owner", created.Name, after.Owners, err)
		}
	}
	if _, err := c.Append("devices/e/0001", []byte(" and more")); err != nil {
		t.Fatalf("the editor appends after the handover: %v", err)
	}
	expectError(t, "the editor removes a handed-over file", c.Remove("devices/e/0001"), fs.ErrPermission)
}

func pendingFor(t *testing.T, f *fixture, fileID, email string) bool {
	t.Helper()
	permissions, err := f.drive(owner).Permissions(ctx, fileID)
	if err != nil {
		t.Fatal(err)
	}
	for _, permission := range permissions {
		if permission.EmailAddress == email && permission.PendingOwner {
			return true
		}
	}
	return false
}

// WS-12, D-067
func TestRemoveMovesToTrashAndReadsFinish(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	ownerBackend, editorBackend, _ := f.sharedLog()
	writer, reader := serve(t, ownerBackend), serve(t, editorBackend)
	if err := writer.Replace("old-segment", []byte("history")); err != nil {
		t.Fatal(err)
	}
	if data, err := reader.Read("old-segment", 0, 3); err != nil || string(data) != "his" {
		t.Fatalf("first part = %q, %v", data, err)
	}
	id := f.find(owner, "old-segment", ownerBackend.RootID())[0].ID
	if err := writer.Remove("old-segment"); err != nil {
		t.Fatal(err)
	}
	if trashed, err := f.drive(owner).Get(ctx, id); err != nil || !trashed.Trashed {
		t.Fatalf("removed file = %+v, %v; want it in the trash", trashed, err)
	}
	if data, err := reader.Read("old-segment", 3, 4); err != nil || string(data) != "tory" {
		t.Fatalf("a read in progress on another device = %q, %v; want it to finish", data, err)
	}
	expectError(t, "a new reader", func() error { _, err := serve(t, f.mustOpen(viewer)).Read("old-segment", 0, -1); return err }(), fs.ErrNotExist)
}

// WS-05, WP-04
func TestViewerIsRefusedWrites(t *testing.T) {
	f := newFixture(t, googletest.Options{})
	ownerBackend, _, viewerBackend := f.sharedLog()
	if err := serve(t, ownerBackend).Replace("log.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	c := serve(t, viewerBackend)
	if data, err := c.Read("log.json", 0, -1); err != nil || string(data) != "{}" {
		t.Fatalf("viewer read = %q, %v", data, err)
	}
	expectError(t, "viewer makes a folder", c.MakeDirectory("devices/v"), fs.ErrPermission)
	expectError(t, "viewer creates a file", c.CreateExclusive("mine"), fs.ErrPermission)
	expectError(t, "viewer appends", func() error { _, err := c.Append("log.json", []byte("x")); return err }(), fs.ErrPermission)
	expectError(t, "viewer replaces", c.Replace("log.json", []byte("x")), fs.ErrPermission)
	expectError(t, "viewer removes", c.Remove("log.json"), fs.ErrPermission)
}
