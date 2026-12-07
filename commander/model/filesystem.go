package model

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// FilesystemSession resolves logical paths against one filesystem root.
type FilesystemSession struct {
	root  DirectoryReader
	local bool
}

func NewLocalFilesystemSession() FilesystemSession {
	return FilesystemSession{root: fsDirectoryReader{os.DirFS("/")}, local: true}
}

func NewReadOnlyFilesystemSession(root fs.FS) FilesystemSession {
	return NewReadOnlyDirectorySession(fsDirectoryReader{root})
}

func NewReadOnlyDirectorySession(root DirectoryReader) FilesystemSession {
	return FilesystemSession{root: root}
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
	entries, err := readNamespaceDirectory(s.root, filesystemPath(fqfp))
	if err != nil {
		return nil, err
	}
	fileTree := NewFileTreeModel()
	if _, _, err := fileTree.addPath(fqfp, NewFileInfo(fqfp, root, nil), stat); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		child := path.Join(fqfp, entry.name)
		if _, _, err := fileTree.addPath(child, NewFileInfo(child, entry.info, nil), stat); err != nil {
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

type namespaceEntry struct {
	name string
	info os.FileInfo
}

func readNamespaceDirectory(fsys DirectoryReader, dir string) ([]namespaceEntry, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := make([]namespaceEntry, 0, len(entries))
	for i := 0; i < len(entries); {
		entry := entries[i]
		name := entry.Name()
		i++
		var info os.FileInfo
		if i < len(entries) && entries[i].Name() == name {
			// A union can list a name more than once. Resolve it through the namespace.
			for i < len(entries) && entries[i].Name() == name {
				i++
			}
			info, err = fsys.Lstat(path.Join(dir, name))
		} else {
			info, err = entry.Info()
		}
		if err != nil {
			return nil, err
		}
		result = append(result, namespaceEntry{name, info})
	}
	return result, nil
}

// CopyPath copies a regular file or directory to a new destination.
func CopyPath(source, destination string) (err error) {
	var created copyArtifacts
	defer func() {
		if err != nil {
			if cleanupErr := created.remove(); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("removing incomplete copy: %w", cleanupErr))
			}
		}
	}()
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return created.copyRegularFile(source, destination, info.Mode(), nil)
	}

	parent, err := filepath.Abs(filepath.Dir(destination))
	if err != nil {
		return err
	}
	for dir := parent; ; dir = filepath.Dir(dir) {
		ancestor, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if os.SameFile(info, ancestor) {
			return fmt.Errorf("cannot copy %q into itself", source)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}

	root, err := created.makeDirectory(destination, nil)
	if err != nil {
		return err
	}
	return created.copyDirectory(source, root, info)
}

type copyArtifact struct {
	path   string
	info   os.FileInfo
	parent *copyArtifact
}

type copyArtifacts []*copyArtifact

func (created *copyArtifacts) add(path string, info os.FileInfo, parent *copyArtifact) *copyArtifact {
	artifact := &copyArtifact{path: path, info: info, parent: parent}
	*created = append(*created, artifact)
	return artifact
}

func (created *copyArtifacts) makeDirectory(path string, parent *copyArtifact) (*copyArtifact, error) {
	info, err := makeCopyDirectory(path)
	if info == nil {
		return nil, err
	}
	return created.add(path, info, parent), err
}

func (artifact *copyArtifact) check() error {
	if artifact.parent != nil {
		if err := artifact.parent.check(); err != nil {
			return err
		}
	}
	info, err := os.Lstat(artifact.path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, artifact.info) {
		return fmt.Errorf("copy destination %q has been replaced", artifact.path)
	}
	return nil
}

func (created copyArtifacts) remove() error {
	var cleanupErr error
	for i := len(created) - 1; i >= 0; i-- {
		artifact := created[i]
		err := artifact.check()
		if err == nil {
			err = os.Remove(artifact.path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return cleanupErr
}

func (created *copyArtifacts) copyDirectory(source string, destination *copyArtifact, sourceInfo os.FileInfo) error {
	var directories []copiedDirectory
	var copyEntries func(string, *copyArtifact, os.FileInfo, []os.FileInfo) error
	copyEntries = func(from string, to *copyArtifact, info os.FileInfo, parents []os.FileInfo) error {
		directories = append(directories, copiedDirectory{to, info.Mode().Perm()})
		parents = append(parents, info)

		entries, err := readNamespaceDirectory(fsDirectoryReader{os.DirFS(from)}, ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child := filepath.Join(from, entry.name)
			target := filepath.Join(to.path, entry.name)
			info := entry.info
			if !info.IsDir() {
				if err := created.copyRegularFile(child, target, info.Mode(), to); err != nil {
					return err
				}
				continue
			}
			if os.SameFile(info, destination.info) {
				return fmt.Errorf("copy of %q reaches its destination through %q", source, child)
			}
			for _, parent := range parents {
				if os.SameFile(info, parent) {
					return fmt.Errorf("directory cycle at %q", child)
				}
			}
			next, err := created.makeDirectory(target, to)
			if err != nil {
				return err
			}
			if err := copyEntries(child, next, info, parents); err != nil {
				return err
			}
		}
		return nil
	}
	if err := copyEntries(source, destination, sourceInfo, nil); err != nil {
		return err
	}

	// Apply source permissions only after the tree is complete, children first.
	for i := len(directories) - 1; i >= 0; i-- {
		dir := directories[i]
		if err := dir.chmod(dir.mode); err != nil {
			// Restore access to directories already changed so the caller can clean up.
			for j := i + 1; j < len(directories); j++ {
				if restoreErr := directories[j].chmod(0700); restoreErr != nil {
					err = errors.Join(err, restoreErr)
				}
			}
			return err
		}
	}
	return nil
}

type copiedDirectory struct {
	artifact *copyArtifact
	mode     os.FileMode
}

func (dir copiedDirectory) chmod(mode os.FileMode) error {
	if err := dir.artifact.check(); err != nil {
		return err
	}
	return os.Chmod(dir.artifact.path, mode)
}

func (created *copyArtifacts) copyRegularFile(source, destination string, mode os.FileMode, parent *copyArtifact) error {
	if !mode.IsRegular() {
		return fmt.Errorf("cannot copy %q with mode %s", source, mode)
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	info, err := output.Stat()
	if err != nil {
		return errors.Join(err, output.Close())
	}
	created.add(destination, info, parent)
	_, err = io.Copy(output, input)
	return errors.Join(err, output.Close())
}
