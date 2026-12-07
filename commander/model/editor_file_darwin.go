package model

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const provenanceAttribute = "com.apple.provenance"

func replacementMetadata(file *os.File, info fs.FileInfo) ([]byte, error) {
	if err := checkReplacementMode(info); err != nil {
		return nil, err
	}
	fd := int(file.Fd())
	var filesystem unix.Statfs_t
	if err := unix.Fstatfs(fd, &filesystem); err != nil {
		return nil, err
	}
	kind := unix.ByteSliceToString(filesystem.Fstypename[:])
	if filesystem.Flags&unix.MNT_LOCAL == 0 || (kind != "apfs" && kind != "hfs") {
		return nil, fmt.Errorf("%w on filesystem %s", ErrSaveUnsupported, kind)
	}
	if info.Sys().(*syscall.Stat_t).Flags != 0 {
		return nil, fmt.Errorf("%w for files with file flags", ErrSaveUnsupported)
	}
	if err := checkFileACL(file); err != nil {
		return nil, err
	}
	var names [len(provenanceAttribute) + 1]byte
	n, err := unix.Flistxattr(fd, names[:])
	if errors.Is(err, unix.ERANGE) || (err == nil && n != 0 && string(names[:n]) != provenanceAttribute+"\x00") {
		return nil, fmt.Errorf("%w for files with extended attributes", ErrSaveUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return readProvenance(fd)
}

func checkFileACL(file *os.File) error {
	// The returned-attribute bitmap includes extended security only when an ACL is present.
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY,
	}
	var result struct {
		length    uint32
		returned  [5]uint32
		reference [2]uint32
	}
	_, _, err := unix.Syscall6(unix.SYS_FGETATTRLIST, file.Fd(), uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&result)), unsafe.Sizeof(result), unix.FSOPT_REPORT_FULLSIZE, 0)
	if err != 0 {
		return err
	}
	if result.returned[0]&unix.ATTR_CMN_RETURNED_ATTRS == 0 {
		return fmt.Errorf("could not verify file access controls")
	}
	if result.returned[0]&unix.ATTR_CMN_EXTENDED_SECURITY != 0 {
		return fmt.Errorf("%w for files with an access control list", ErrSaveUnsupported)
	}
	return nil
}

func readProvenance(fd int) ([]byte, error) {
	size, err := unix.Fgetxattr(fd, provenanceAttribute, nil)
	if errors.Is(err, unix.ENOATTR) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data := make([]byte, size)
	n, err := unix.Fgetxattr(fd, provenanceAttribute, data)
	if err != nil {
		return nil, err
	}
	if n != size {
		return nil, fmt.Errorf("file provenance changed while reading")
	}
	return data, nil
}

func applyReplacementMetadata(file *os.File, original []byte) error {
	fd := int(file.Fd())
	staged, err := readProvenance(fd)
	if err != nil || bytes.Equal(staged, original) {
		return err
	}
	if original == nil {
		return unix.Fremovexattr(fd, provenanceAttribute)
	}
	return unix.Fsetxattr(fd, provenanceAttribute, original, 0)
}
