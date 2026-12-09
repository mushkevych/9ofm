package model

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
)

var ErrSaveUnsupported = errors.New("safe file replacement is unsupported")
var ErrSaveConflict = errors.New("the file changed on disk since it was opened")

// EditorSaveWarning reports a verified save with a replacement recovery warning.
type EditorSaveWarning struct{ Err error }

func (w *EditorSaveWarning) Error() string { return w.Err.Error() }
func (w *EditorSaveWarning) Unwrap() error { return w.Err }

type EditorFile struct {
	path        string
	limit       int64
	directory   *os.Root
	baseline    editorSnapshot
	parent      fs.FileInfo
	unavailable error
	mu          sync.Mutex
}

type editorSnapshot struct {
	info       fs.FileInfo
	digest     [sha256.Size]byte
	provenance []byte
}

func (s FilesystemSession) OpenEditorFile(logicalPath string, limit int64) (*EditorFile, []byte, error) {
	root, ok := s.root.(fsDirectoryReader)
	if s.ReadOnly() || !ok {
		return nil, nil, fmt.Errorf("this filesystem session is read-only")
	}
	if !strings.HasPrefix(logicalPath, "/") {
		return nil, nil, fmt.Errorf("expected a path under /")
	}
	logicalPath = path.Clean(logicalPath)
	if logicalPath == "/" {
		return nil, nil, fmt.Errorf("select a file instead of a directory")
	}
	if err := checkTextPath(filesystemPath(logicalPath), limit); err != nil {
		return nil, nil, err
	}
	return openEditorFile(root.FS, logicalPath, limit)
}

// SnapshotInfo returns the metadata of the opened or most recently saved file.
func (f *EditorFile) SnapshotInfo() fs.FileInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.baseline.info
}

func (f *EditorFile) SaveUnavailable() error {
	return f.unavailable
}

func (f *EditorFile) Save(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unavailable != nil {
		return f.unavailable
	}
	if f.directory == nil {
		return os.ErrClosed
	}
	if int64(len(data)) > f.limit {
		return fmt.Errorf("edited file exceeds the %d-byte text limit", f.limit)
	}
	return f.save(data, (*os.File).Write)
}

func (f *EditorFile) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.directory == nil {
		return nil
	}
	err := f.directory.Close()
	f.directory = nil
	return err
}

func (f *EditorFile) removeStagingFile(name string, created fs.FileInfo) error {
	info, err := f.directory.Lstat(name)
	if err == nil && os.SameFile(info, created) {
		err = f.directory.Remove(name)
	}
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("remove temporary file: %w", err)
}
