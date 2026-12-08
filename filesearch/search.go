package filesearch

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/mushkevych/9ofm/internal/direntries"
)

type ContextID uint64

// Reader uses io/fs names relative to the namespace root.
type Reader interface {
	Lstat(string) (fs.FileInfo, error)
	ReadDir(string) ([]fs.DirEntry, error)
}

type Result struct {
	ContextID ContextID
	FullPath  string
	Info      fs.FileInfo
}

// Bound recursion even when the backend aliases an ancestor directory.
const maxDepth = 128

// Search searches the children of the query root. It returns any matches
// collected before a traversal error. A nonzero identity belongs to the
// supplied filesystem context for its lifetime.
func Search(reader Reader, id ContextID, query Query) ([]Result, error) {
	root, match, err := query.prepare()
	if err != nil {
		return nil, err
	}
	if reader == nil || id == 0 {
		return nil, fmt.Errorf("search requires a filesystem context")
	}

	info, err := reader.Lstat(relativePath(root))
	if err != nil {
		return nil, fmt.Errorf("inspect search root %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("search root %q must be a directory: %w", root, fs.ErrInvalid)
	}

	var results []Result
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		entries, err := direntries.Read(reader, relativePath(dir))
		if err != nil {
			return fmt.Errorf("read search directory %q: %w", dir, err)
		}
		for _, entry := range entries {
			if !query.IncludeHidden && strings.HasPrefix(entry.Name, ".") {
				continue
			}
			fullPath := path.Join(dir, entry.Name)
			isDir := entry.Info.IsDir()
			if ((isDir && query.IncludeDirectories) || (!isDir && query.IncludeFiles)) && match(entry.Name) {
				results = append(results, Result{ContextID: id, FullPath: fullPath, Info: entry.Info})
			}
			if query.Recursive && isDir {
				if depth == maxDepth {
					return fmt.Errorf("search depth limit reached at %q", fullPath)
				}
				if err := walk(fullPath, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err = walk(root, 0)
	return results, err
}
