// docs/code/drivebackend.md#backendgo

package drivebackend

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gunesis-game/eventlog/internal/drive"
	"github.com/gunesis-game/eventlog/internal/filesystem"
)

type Options struct {
	Owner     string
	Account   string
	CacheFile string
}

type Backend struct {
	ctx     context.Context
	drive   *drive.Client
	owner   string
	account string
	root    string

	mu      sync.Mutex
	ids     map[string]string
	folders map[string]bool
	content map[string][]byte
}

var _ filesystem.Backend = (*Backend)(nil)

func Open(ctx context.Context, client *drive.Client, options Options) (*Backend, error) {
	if options.Owner == "" || options.Account == "" {
		return nil, errors.New("drive backend: owner and account are required")
	}
	root, err := findRoot(ctx, client, options)
	if err != nil {
		return nil, err
	}
	b := &Backend{
		ctx:     ctx,
		drive:   client,
		owner:   strings.ToLower(options.Owner),
		account: strings.ToLower(options.Account),
		root:    root,
		ids:     map[string]string{"": root},
		folders: map[string]bool{"": true},
		content: map[string][]byte{},
	}
	if b.isOwner() {
		if err := acceptPendingOffers(ctx, client, b.owner, root); err != nil {
			return nil, fmt.Errorf("drive backend: accept ownership offers: %w", err)
		}
	}
	return b, nil
}

func (b *Backend) isOwner() bool {
	return b.account == b.owner
}

func (b *Backend) RootID() string {
	return b.root
}

func mapError(op, p string, err error) error {
	var driveErr *drive.Error
	if errors.As(err, &driveErr) {
		switch {
		case driveErr.Status == 404:
			return fmt.Errorf("%s %s: %w", op, p, fs.ErrNotExist)
		case driveErr.Status == 403 && driveErr.Reason != "rateLimitExceeded" && driveErr.Reason != "userRateLimitExceeded":
			return fmt.Errorf("%s %s: %w: %v", op, p, fs.ErrPermission, err)
		}
	}
	return fmt.Errorf("%s %s: %w", op, p, err)
}

func quote(value string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + "'"
}

func oldest(files []drive.File) (drive.File, bool) {
	if len(files) == 0 {
		return drive.File{}, false
	}
	slices.SortFunc(files, func(a, c drive.File) int {
		if order := a.CreatedTime.Compare(c.CreatedTime); order != 0 {
			return order
		}
		return strings.Compare(a.ID, c.ID)
	})
	return files[0], true
}

func (b *Backend) childLocked(parentPath, name string) (drive.File, bool, error) {
	parent, ok := b.ids[parentPath]
	if !ok {
		var err error
		if parent, err = b.resolveLocked(parentPath); err != nil {
			return drive.File{}, false, err
		}
	}
	files, err := b.drive.List(b.ctx, "name = "+quote(name)+" and "+quote(parent)+" in parents and trashed = false", "createdTime")
	if err != nil {
		return drive.File{}, false, mapError("look up", path.Join(parentPath, name), err)
	}
	found, ok := oldest(files)
	return found, ok, nil
}

func (b *Backend) resolveLocked(p string) (string, error) {
	if id, ok := b.ids[p]; ok {
		return id, nil
	}
	parentPath, name := path.Split(p)
	parentPath = strings.TrimSuffix(parentPath, "/")
	found, ok, err := b.childLocked(parentPath, name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	}
	b.ids[p] = found.ID
	b.folders[p] = found.IsFolder()
	return found.ID, nil
}

func (b *Backend) fileLocked(p string) (string, error) {
	id, err := b.resolveLocked(p)
	if err != nil {
		return "", err
	}
	if b.folders[p] {
		return "", fmt.Errorf("%s is a folder", p)
	}
	return id, nil
}

func (b *Backend) forgetLocked(p string) {
	if id, ok := b.ids[p]; ok {
		delete(b.content, id)
	}
	delete(b.ids, p)
	delete(b.folders, p)
}

func (b *Backend) contentLocked(p, id string) ([]byte, error) {
	if data, ok := b.content[id]; ok {
		return data, nil
	}
	data, err := b.drive.Download(b.ctx, id, 0, -1)
	if err != nil {
		return nil, mapError("read", p, err)
	}
	return data, nil
}

func (b *Backend) uploadLocked(p, id string, data []byte) error {
	if _, err := b.drive.UpdateContent(b.ctx, id, data); err != nil {
		delete(b.content, id)
		return mapError("write", p, err)
	}
	b.content[id] = data
	return nil
}

func (b *Backend) createLocked(p string, data []byte) (string, error) {
	parentPath, name := path.Split(p)
	parentPath = strings.TrimSuffix(parentPath, "/")
	parent, err := b.resolveLocked(parentPath)
	if err != nil {
		return "", err
	}
	created, err := b.drive.Create(b.ctx, name, parent, data)
	if err != nil {
		return "", mapError("create", p, err)
	}
	winner, ok, err := b.childLocked(parentPath, name)
	if err != nil {
		return "", err
	}
	// Drive's list results may lag behind a successful create. Recheck once,
	// after a short delay, when the first lookup doesn't show a competing file.
	// This bounds the additional quota cost to one list request per create.
	if !ok || winner.ID == created.ID {
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-b.ctx.Done():
			timer.Stop()
			return "", b.ctx.Err()
		case <-timer.C:
		}
		winner, ok, err = b.childLocked(parentPath, name)
		if err != nil {
			return "", err
		}
	}
	if ok && winner.ID != created.ID {
		trashed := true
		_, _ = b.drive.Update(b.ctx, created.ID, drive.Changes{Trashed: &trashed})
		b.ids[p] = winner.ID
		b.folders[p] = winner.IsFolder()
		return "", fmt.Errorf("create %s: %w", p, fs.ErrExist)
	}
	b.ids[p] = created.ID
	b.folders[p] = false
	b.content[created.ID] = data
	if !b.isOwner() {
		if err := offerOwnership(b.ctx, b.drive, created.ID, b.owner); err != nil {
			return "", fmt.Errorf("offer %s to the owner: %w", p, err)
		}
	}
	return created.ID, nil
}

func (b *Backend) MakeDirectory(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p == "" {
		return nil
	}
	current := ""
	for _, name := range strings.Split(p, "/") {
		parentPath := current
		current = path.Join(current, name)
		if _, err := b.resolveLocked(current); err == nil {
			if !b.folders[current] {
				return fmt.Errorf("make folder %s: %s is a file", p, current)
			}
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		created, err := b.drive.CreateFolder(b.ctx, name, b.ids[parentPath], nil)
		if err != nil {
			return mapError("make folder", current, err)
		}
		winner, ok, err := b.childLocked(parentPath, name)
		if err != nil {
			return err
		}
		if !ok {
			winner = created
		}
		if winner.ID != created.ID {
			trashed := true
			_, _ = b.drive.Update(b.ctx, created.ID, drive.Changes{Trashed: &trashed})
		} else if !b.isOwner() {
			if err := offerOwnership(b.ctx, b.drive, created.ID, b.owner); err != nil {
				return fmt.Errorf("offer %s to the owner: %w", current, err)
			}
		}
		b.ids[current] = winner.ID
		b.folders[current] = true
	}
	return nil
}

func (b *Backend) CreateExclusive(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, err := b.resolveLocked(p); err == nil {
		return fmt.Errorf("create %s: %w", p, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err := b.createLocked(p, []byte{})
	return err
}

func (b *Backend) Read(p string, offset, length int64) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := b.fileLocked(p)
	if err != nil {
		return nil, err
	}
	if data, ok := b.content[id]; ok {
		return rangeOf(p, data, offset, length)
	}
	if length < 0 {
		data, err := b.drive.Download(b.ctx, id, 0, -1)
		if err != nil {
			return nil, mapError("read", p, err)
		}
		return rangeOf(p, data, offset, length)
	}
	data, err := b.drive.Download(b.ctx, id, offset, length)
	if err != nil {
		return nil, mapError("read", p, err)
	}
	if int64(len(data)) != length {
		return nil, fmt.Errorf("read %s at %d: got %d bytes, want %d", p, offset, len(data), length)
	}
	return data, nil
}

func rangeOf(p string, data []byte, offset, length int64) ([]byte, error) {
	size := int64(len(data))
	if length < 0 {
		length = size - offset
	}
	if offset < 0 || length < 0 || offset+length > size {
		return nil, fmt.Errorf("read %s at %d for %d beyond size %d", p, offset, length, size)
	}
	return slices.Clone(data[offset : offset+length]), nil
}

func (b *Backend) Append(p string, data []byte) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := b.fileLocked(p)
	if err != nil {
		return 0, err
	}
	current, err := b.contentLocked(p, id)
	if err != nil {
		return 0, err
	}
	next := append(slices.Clip(current), data...)
	if err := b.uploadLocked(p, id, next); err != nil {
		return 0, err
	}
	return int64(len(next)), nil
}

func (b *Backend) Truncate(p string, size int64) error {
	if size < 0 {
		return fmt.Errorf("truncate %s to negative size %d", p, size)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := b.fileLocked(p)
	if err != nil {
		return err
	}
	current, err := b.contentLocked(p, id)
	if err != nil {
		return err
	}
	next := make([]byte, size)
	copy(next, current)
	return b.uploadLocked(p, id, next)
}

func (b *Backend) Sync(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, err := b.fileLocked(p)
	return err
}

func (b *Backend) Replace(p string, data []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	data = slices.Clone(data)
	id, err := b.fileLocked(p)
	if errors.Is(err, fs.ErrNotExist) {
		_, err := b.createLocked(p, data)
		return err
	}
	if err != nil {
		return err
	}
	return b.uploadLocked(p, id, data)
}

func (b *Backend) Rename(from, to string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	fromID, err := b.fileLocked(from)
	if err != nil {
		return err
	}
	toID, err := b.fileLocked(to)
	switch {
	case err == nil:
		data, err := b.contentLocked(from, fromID)
		if err != nil {
			return err
		}
		if err := b.uploadLocked(to, toID, slices.Clone(data)); err != nil {
			return err
		}
		if err := b.trashLocked(from, fromID); err != nil {
			return err
		}
	case errors.Is(err, fs.ErrNotExist):
		fromParent, _ := path.Split(from)
		toParent, toName := path.Split(to)
		fromParent, toParent = strings.TrimSuffix(fromParent, "/"), strings.TrimSuffix(toParent, "/")
		changes := drive.Changes{Name: &toName}
		if fromParent != toParent {
			newParent, err := b.resolveLocked(toParent)
			if err != nil {
				return err
			}
			changes.AddParents = []string{newParent}
			changes.RemoveParents = []string{b.ids[fromParent]}
		}
		if _, err := b.drive.Update(b.ctx, fromID, changes); err != nil {
			return mapError("rename", from, err)
		}
		data, cached := b.content[fromID]
		b.forgetLocked(from)
		b.ids[to] = fromID
		b.folders[to] = false
		if cached {
			b.content[fromID] = data
		}
	default:
		return err
	}
	return nil
}

func (b *Backend) trashLocked(p, id string) error {
	trashed := true
	if _, err := b.drive.Update(b.ctx, id, drive.Changes{Trashed: &trashed}); err != nil {
		return mapError("remove", p, err)
	}
	b.forgetLocked(p)
	return nil
}

func (b *Backend) Remove(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := b.fileLocked(p)
	if err != nil {
		return err
	}
	return b.trashLocked(p, id)
}

func (b *Backend) List(p string) ([]filesystem.Entry, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	id, err := b.resolveLocked(p)
	if err != nil {
		return nil, err
	}
	if !b.folders[p] {
		return nil, fmt.Errorf("list %s: not a folder", p)
	}
	files, err := b.drive.List(b.ctx, quote(id)+" in parents and trashed = false", "createdTime")
	if err != nil {
		return nil, mapError("list", p, err)
	}
	byName := map[string][]drive.File{}
	var names []string
	for _, f := range files {
		if _, seen := byName[f.Name]; !seen {
			names = append(names, f.Name)
		}
		byName[f.Name] = append(byName[f.Name], f)
	}
	listing := make([]filesystem.Entry, 0, len(names))
	for _, name := range names {
		winner, _ := oldest(byName[name])
		listing = append(listing, filesystem.Entry{Name: name, Dir: winner.IsFolder()})
	}
	return listing, nil
}

var ErrNoLocks = errors.New("drive backend: ownership locks live in the device state directory")

func (b *Backend) Lock(string) error {
	return ErrNoLocks
}

func (b *Backend) Unlock(string) error {
	return ErrNoLocks
}

func (b *Backend) Close() error {
	return nil
}
