package fileops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func renameNoReplace(source, destination string) error {
	if filepath.Dir(source) != filepath.Dir(destination) {
		return fmt.Errorf("moving between directories on Plan 9: %w", errors.ErrUnsupported)
	}
	var dir syscall.Dir
	dir.Null()
	dir.Name = filepath.Base(destination)
	buf := make([]byte, syscall.STATFIXLEN+len(dir.Name))
	n, err := dir.Marshal(buf)
	if err == nil {
		// A name-only wstat leaves collision handling to the file server.
		err = syscall.Wstat(source, buf[:n])
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: source, New: destination, Err: err}
	}
	return nil
}
