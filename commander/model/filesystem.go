package model

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/mushkevych/9ofm/filesearch"
	"github.com/mushkevych/9ofm/internal/direntries"
)

// FilesystemSession resolves logical paths against one filesystem root.
type FilesystemSession struct {
	root      DirectoryReader
	local     bool
	id        filesearch.ContextID
	namespace filesearch.Namespace
}

var nextFilesystemContext atomic.Uint64

func NewLocalFilesystemSession() FilesystemSession {
	return FilesystemSession{root: fsDirectoryReader{os.DirFS("/")}, local: true, id: filesearch.ContextID(nextFilesystemContext.Add(1))}
}

func NewReadOnlyFilesystemSession(root fs.FS) FilesystemSession {
	return NewReadOnlyDirectorySession(fsDirectoryReader{root})
}

// NewPlan9DirectorySession creates a read-only session backed by 9P paths.
func NewPlan9DirectorySession(root DirectoryReader) FilesystemSession {
	session := NewReadOnlyDirectorySession(root)
	session.namespace = filesearch.Plan9Namespace
	return session
}

func NewReadOnlyDirectorySession(root DirectoryReader) FilesystemSession {
	return FilesystemSession{root: root, id: filesearch.ContextID(nextFilesystemContext.Add(1))}
}

// Search searches entries using this session's namespace-relative paths.
func (s FilesystemSession) Search(query filesearch.Query) (filesearch.Report, error) {
	return filesearch.Search(s.root, s.id, s.namespace, query)
}

func (s FilesystemSession) ContextID() filesearch.ContextID { return s.id }

// WalkSearch streams entries from this filesystem session.
func (s FilesystemSession) WalkSearch(ctx context.Context, query filesearch.Query,
	emit func(filesearch.Result) error, progress func(filesearch.Progress)) (filesearch.Report, error) {
	return filesearch.Walk(ctx, s.root, s.id, s.namespace, query, emit, progress)
}

// ValidateSearchResult checks a stored result in its original context.
func (s FilesystemSession) ValidateSearchResult(result filesearch.Result) error {
	_, err := s.RevalidateSearchResult(result)
	return err
}

// RevalidateSearchResult returns fresh metadata for the same search object.
func (s FilesystemSession) RevalidateSearchResult(result filesearch.Result) (filesearch.Result, error) {
	if s.id == 0 || s.id != result.ContextID {
		return filesearch.Result{}, errors.New("search result filesystem has been detached")
	}
	if result.Info == nil || !strings.HasPrefix(result.FullPath, "/") ||
		!fs.ValidPath(filesystemPath(result.FullPath)) {
		return filesearch.Result{}, errors.New("invalid search result")
	}
	current, err := s.root.Lstat(filesystemPath(result.FullPath))
	if err != nil {
		return filesearch.Result{}, fmt.Errorf("search result is stale or unavailable: %w", err)
	}
	if !result.MatchesSnapshot(current) {
		return filesearch.Result{}, errors.New("search result has been replaced. Run the search again")
	}
	result.Info = current
	return result, nil
}

// MatchesSearchQuery checks a refreshed result against this session's query rules.
func (s FilesystemSession) MatchesSearchQuery(query filesearch.Query, result filesearch.Result) bool {
	return s.id == result.ContextID && query.Matches(result, s.namespace)
}

type DirectoryReader interface {
	Stat(string) (fs.FileInfo, error)
	Lstat(string) (fs.FileInfo, error)
	ReadDir(string) ([]fs.DirEntry, error)
}

type fsDirectoryReader struct{ fs.FS }

func (r fsDirectoryReader) Stat(name string) (fs.FileInfo, error)      { return fs.Stat(r.FS, name) }
func (r fsDirectoryReader) Lstat(name string) (fs.FileInfo, error)     { return fs.Lstat(r.FS, name) }
func (r fsDirectoryReader) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(r.FS, name) }

func (r fsDirectoryReader) OpenDirectory(name string) (fs.ReadDirFile, error) {
	file, err := r.FS.Open(name)
	if err != nil {
		return nil, err
	}
	if directory, ok := file.(fs.ReadDirFile); ok {
		return directory, nil
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return nil, errors.ErrUnsupported
}

func (s FilesystemSession) ReadOnly() bool {
	return !s.local
}

var ErrNotDirectory = errors.New("not a directory")

// ReadFileTree reads a directory in the current process namespace.
func ReadFileTree(fqfp string) (*FileTreeModel, error) {
	return NewLocalFilesystemSession().ReadFileTree(fqfp)
}

func (s FilesystemSession) ReadFileTree(fqfp string) (*FileTreeModel, error) {
	if s.local {
		var err error
		fqfp, err = filepath.Abs(fqfp)
		if err != nil {
			return nil, err
		}
	}
	if !strings.HasPrefix(fqfp, "/") {
		return nil, fmt.Errorf("open %q through a path under / in the current namespace", fqfp)
	}
	fqfp = path.Clean(fqfp)
	stat := func(logicalPath string) (os.FileInfo, error) {
		return s.root.Stat(filesystemPath(logicalPath))
	}
	root, err := stat(fqfp)
	if err != nil {
		return nil, err
	}
	if !root.IsDir() {
		return nil, fmt.Errorf("%q: %w", fqfp, ErrNotDirectory)
	}
	entries, err := direntries.Read(s.root, filesystemPath(fqfp))
	if err != nil {
		return nil, err
	}
	fileTree := NewFileTreeModel()
	if _, _, err := fileTree.addPath(fqfp, NewFileInfo(fqfp, root, nil), stat); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		child := path.Join(fqfp, entry.Name)
		if _, _, err := fileTree.addPath(child, NewFileInfo(child, entry.Info, nil), stat); err != nil {
			return nil, err
		}
	}
	if err := fileTree.SetPwd(fqfp); err != nil {
		return nil, err
	}
	return fileTree, nil
}

func filesystemPath(logicalPath string) string {
	if logicalPath == "/" {
		return "."
	}
	return strings.TrimPrefix(logicalPath, "/")
}
