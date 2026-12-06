package model

import (
	"os"
	"syscall"
)

func makeCopyDirectory(path string) error {
	// Go's Plan 9 Mkdir checks for existence separately from creating the directory.
	fd, err := syscall.Create(path, syscall.O_RDONLY|syscall.O_EXCL, syscall.DMDIR|0700)
	if err != nil {
		return &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	return syscall.Close(fd)
}
