package fileops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func renameNoReplace(source, destination string) error {
	if filepath.Dir(source) != filepath.Dir(destination) {
		return fmt.Errorf("moving between directories on Plan 9: %w", errNativeRelocation)
	}
	// The server checks its own directory. Look up the destination through
	// the namespace too, since a different union layer may already own it.
	if _, err := os.Lstat(destination); err == nil {
		return &os.LinkError{Op: "rename", Old: source, New: destination, Err: fs.ErrExist}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return &os.LinkError{Op: "rename", Old: source, New: destination, Err: err}
	}
	var dir syscall.Dir
	dir.Null()
	dir.Name = filepath.Base(destination)
	buf := make([]byte, syscall.STATFIXLEN+len(dir.Name))
	n, err := dir.Marshal(buf)
	if err == nil {
		// Keep the server's collision check for names in the backing directory.
		err = syscall.Wstat(source, buf[:n])
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: source, New: destination, Err: err}
	}
	return nil
}
