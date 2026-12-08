package model

import (
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

func replacementMetadata(file *os.File, info fs.FileInfo) ([]byte, error) {
	if err := checkReplacementMode(info); err != nil {
		return nil, err
	}
	fd := int(file.Fd())
	var filesystem unix.Statfs_t
	if err := unix.Fstatfs(fd, &filesystem); err != nil {
		return nil, err
	}
	switch uint32(filesystem.Type) {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC,
		unix.TMPFS_MAGIC, unix.OVERLAYFS_SUPER_MAGIC:
	default:
		return nil, fmt.Errorf("%w on filesystem %#x", ErrSaveUnsupported, filesystem.Type)
	}
	size, err := unix.Flistxattr(fd, nil)
	if err != nil {
		return nil, err
	}
	if size != 0 {
		return nil, fmt.Errorf("%w for files with extended attributes or access control lists", ErrSaveUnsupported)
	}
	return nil, nil
}

func applyReplacementMetadata(_ *os.File, _ []byte) error {
	return nil
}
