// docs/code/filesystem.md#osbackendgo

package filesystem

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type OSBackend struct {
	root string

	mu       sync.Mutex
	handles  map[string]*os.File
	readOnly map[string]bool
	locks    map[string]*os.File
}

func NewOSBackend(directory string) (*OSBackend, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create storage directory %q: %w", directory, err)
	}
	return &OSBackend{root: directory, handles: make(map[string]*os.File), readOnly: make(map[string]bool), locks: make(map[string]*os.File)}, nil
}

func (b *OSBackend) native(p string) string {
	return filepath.Join(b.root, filepath.FromSlash(p))
}

func (b *OSBackend) readHandle(p string) (*os.File, error) {
	if f, ok := b.handles[p]; ok {
		return f, nil
	}
	f, err := os.OpenFile(b.native(p), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrPermission) {
		f, err = os.Open(b.native(p))
		b.readOnly[p] = err == nil
	}
	if err != nil {
		return nil, err
	}
	b.handles[p] = f
	return f, nil
}

func (b *OSBackend) writeHandle(p string) (*os.File, error) {
	if f, ok := b.handles[p]; ok && !b.readOnly[p] {
		return f, nil
	}
	b.release(p)
	f, err := os.OpenFile(b.native(p), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	b.handles[p] = f
	return f, nil
}

func (b *OSBackend) release(p string) {
	if f, ok := b.handles[p]; ok {
		_ = f.Close()
		delete(b.handles, p)
		delete(b.readOnly, p)
	}
}

func (b *OSBackend) MakeDirectory(p string) error {
	return os.MkdirAll(b.native(p), 0o700)
}

func (b *OSBackend) CreateExclusive(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, err := os.OpenFile(b.native(p), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	b.handles[p] = f
	return syncDirectory(filepath.Dir(b.native(p)))
}

func (b *OSBackend) Read(p string, offset, length int64) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, err := b.readHandle(p)
	if err != nil {
		return nil, err
	}
	if length < 0 {
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		length = info.Size() - offset
		if length < 0 {
			return nil, fmt.Errorf("read %s at %d beyond size %d", p, offset, info.Size())
		}
	}
	data := make([]byte, length)
	if _, err := f.ReadAt(data, offset); err != nil {
		return nil, fmt.Errorf("read %s at %d: %w", p, offset, err)
	}
	return data, nil
}

func (b *OSBackend) Append(p string, data []byte) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, err := b.writeHandle(p)
	if err != nil {
		return 0, err
	}
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	for written := 0; written < len(data); {
		n, err := f.Write(data[written:])
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, errors.New("short write")
		}
		written += n
	}
	return end + int64(len(data)), nil
}

func (b *OSBackend) Truncate(p string, size int64) error {
	if size < 0 {
		return fmt.Errorf("truncate %s to negative size %d", p, size)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	f, err := b.writeHandle(p)
	if err != nil {
		return err
	}
	return f.Truncate(size)
}

func (b *OSBackend) Sync(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, err := b.writeHandle(p)
	if err != nil {
		return err
	}
	return f.Sync()
}

func (b *OSBackend) Replace(p string, data []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	target := b.native(p)
	temporary := target + ".tmp"
	f, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(temporary)
		return err
	}
	b.release(p)
	if err := renameWithRetry(temporary, target); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return syncDirectory(filepath.Dir(target))
}

func (b *OSBackend) Rename(from, to string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.release(from)
	b.release(to)
	if err := renameWithRetry(b.native(from), b.native(to)); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(b.native(to)))
}

func (b *OSBackend) Remove(p string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.release(p)
	return os.Remove(b.native(p))
}

func (b *OSBackend) List(p string) ([]Entry, error) {
	entries, err := os.ReadDir(b.native(p))
	if err != nil {
		return nil, err
	}
	listing := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		listing = append(listing, Entry{Name: entry.Name(), Dir: entry.IsDir()})
	}
	return listing, nil
}

func (b *OSBackend) Lock(name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, held := b.locks[name]; held {
		return ErrLocked
	}
	f, err := acquireLock(b.native(name))
	if errors.Is(err, fs.ErrPermission) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrLocked, err)
	}
	b.locks[name] = f
	return nil
}

func (b *OSBackend) Unlock(name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	f, held := b.locks[name]
	if !held {
		return fs.ErrNotExist
	}
	delete(b.locks, name)
	return f.Close()
}

func (b *OSBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var errs []error
	for p, f := range b.handles {
		errs = append(errs, f.Close())
		delete(b.handles, p)
	}
	for name, f := range b.locks {
		errs = append(errs, f.Close())
		delete(b.locks, name)
	}
	return errors.Join(errs...)
}

func renameWithRetry(old, new string) error {
	err := os.Rename(old, new)
	for attempt := 0; err != nil && runtime.GOOS == "windows" && attempt < 20; attempt++ {
		time.Sleep(10 * time.Millisecond)
		err = os.Rename(old, new)
	}
	return err
}

func syncDirectory(directory string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
