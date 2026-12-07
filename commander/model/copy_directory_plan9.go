package model

import (
	"errors"
	"os"
	"syscall"
)

func makeCopyDirectory(path string) (os.FileInfo, error) {
	// Go's Plan 9 Mkdir checks for existence separately from creating the directory.
	fd, err := syscall.Create(path, syscall.O_RDONLY|syscall.O_EXCL, syscall.DMDIR|0700)
	if err != nil {
		return nil, &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	return info, errors.Join(err, file.Close())
}
