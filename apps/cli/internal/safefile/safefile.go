// Package safefile writes small private files that are never half written.
package safefile

import (
	"os"
	"path/filepath"
)

// Write replaces a file at once and leaves it readable by its owner only.
func Write(path string, data []byte) error {
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	// A mounted folder can belong to somebody else. The file's own rights
	// protect it then, so this failure stops nothing.
	_ = os.Chmod(folder, 0o700)
	// A linked file stays a link; what it points to is replaced.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	draft, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(draft.Name()) }()
	_, err = draft.Write(data)
	if err == nil {
		err = draft.Sync()
	}
	if closed := draft.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(draft.Name(), path)
}
