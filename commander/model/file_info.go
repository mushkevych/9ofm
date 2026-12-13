//go:build plan9 || linux || darwin
// +build plan9 linux darwin

package model

import (
	"fmt"
	"os"
)

// FileInfo contains filesystem metadata for a FileNode.
type FileInfo struct {
	// fully qualified file path: slash-delimited string from the root ('/') to the desired node (e.g. '/a/node/fqfp')
	Fqfp     string
	Linkname string
	Size     int64
	Mode     os.FileMode
	Uid      string // User Id - owner of the file
	Gid      string // Group Id - owner of the file
	Err      error  // error discovered while retrieving metadata about this file, such as Insufficient Permission
	snapshot os.FileInfo
}

// NewFileInfo records metadata from a filesystem lookup.
func NewFileInfo(fqfp string, info os.FileInfo, err error) FileInfo {
	if info == nil {
		return FileInfo{Fqfp: fqfp, Uid: "N/A", Gid: "N/A", Err: err}
	}
	UID, GID := GetXid(info)

	return FileInfo{
		Fqfp:     fqfp,
		Linkname: info.Name(),
		Size:     info.Size(),
		Mode:     info.Mode(),
		Uid:      UID,
		Gid:      GID,
		Err:      err,
		snapshot: info,
	}
}

func (info *FileInfo) String() string {
	return fmt.Sprintf("%v %v isDir=%v", info.Fqfp, info.Size, info.IsDir())
}

func (info *FileInfo) IsDir() bool {
	return info.Mode.IsDir()
}

// SameEntry checks that current refers to the entry seen during enumeration.
func (info *FileInfo) SameEntry(current os.FileInfo) bool {
	return info.snapshot != nil && os.SameFile(info.snapshot, current)
}

// Clone clones given FileInfo
func (info *FileInfo) Clone() *FileInfo {
	if info == nil {
		return nil
	}
	return &FileInfo{
		Fqfp:     info.Fqfp,
		Linkname: info.Linkname,
		Size:     info.Size,
		Mode:     info.Mode,
		Uid:      info.Uid,
		Gid:      info.Gid,
		Err:      info.Err,
		snapshot: info.snapshot,
	}
}

// Compare marks changes in mode, owner, or group.
func (info *FileInfo) Compare(other FileInfo) DiffType {
	if info.Mode == other.Mode && info.Uid == other.Uid && info.Gid == other.Gid {
		return Unmodified
	}
	return Modified
}
