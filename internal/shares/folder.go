package shares

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/luiscleto/shepherdr/internal/uploads"
)

// Tickets keep their files with the same owner-only folder, lock and atomic
// replacement as shared files, so both stores use these.

// OpenFolder opens or creates dir as an owner-only 0700 folder and locks it
// for this process; what names the folder in errors. If another process holds
// it the error is ErrInUse and nothing changed.
func OpenFolder(dir, what string) (*os.Root, *os.File, error) {
	if !filepath.IsAbs(dir) {
		return nil, nil, fmt.Errorf("%s must be an absolute path", what)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create %s: %w", what, err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, nil, err
	}
	if !uploads.OwnerOnlyDirectory(info) {
		return nil, nil, fmt.Errorf("%s %s must be an owner-only 0700 folder", what, dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	lock, err := root.Open(".")
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	fail := func(err error) (*os.Root, *os.File, error) {
		lock.Close()
		root.Close()
		return nil, nil, err
	}
	opened, err := lock.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return fail(fmt.Errorf("%s changed while it was opened", what))
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return fail(ErrInUse)
		}
		return fail(fmt.Errorf("lock %s: %w", what, err))
	}
	return root, lock, nil
}

// ReplaceFile replaces name in the folder dir, open as root, with data in one
// step: a reader, or a restart after a stop at any moment, finds the whole
// old file or the whole new one. A stop before the rename can leave a file
// whose name starts with temporary.
func ReplaceFile(root *os.Root, dir, name, temporary string, data []byte) error {
	file, err := os.CreateTemp(dir, temporary+"*")
	if err != nil {
		return err
	}
	written := file.Name()
	defer os.Remove(written)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(written, filepath.Join(dir, name)); err != nil {
		return err
	}
	return SyncDirectory(root, ".")
}

// SyncDirectory makes the renames and removals in a folder durable.
func SyncDirectory(root *os.Root, name string) error {
	directory, err := root.Open(name)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
