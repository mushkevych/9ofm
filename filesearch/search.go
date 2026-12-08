package filesearch

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

type ContextID uint64

// Reader uses io/fs names relative to the namespace root.
type Reader interface {
	Lstat(string) (fs.FileInfo, error)
	ReadDir(string) ([]fs.DirEntry, error)
}

type directoryOpener interface {
	OpenDirectory(string) (fs.ReadDirFile, error)
}

type Result struct {
	ContextID ContextID
	FullPath  string
	Info      fs.FileInfo
}

type Report struct {
	Results            []Result
	ScannedEntries     int
	ScannedDirectories int
	PolicySkips        int
	CycleSkips         int
	ErrorCount         int
	Issues             []Issue
	// Limit names the limit that stopped traversal or, otherwise, pruned a subtree.
	Limit string
	// Complete means all eligible directories were searched.
	Complete bool
}

// Search searches the children of the query root. A nonzero identity belongs
// to the supplied filesystem context for its lifetime. Fatal errors and
// resource limits leave the matches collected so far in the report.
func Search(reader Reader, id ContextID, namespace Namespace, query Query) (Report, error) {
	return search(reader, id, namespace, query, defaultLimits)
}

func search(reader Reader, id ContextID, namespace Namespace, query Query, budget limits) (Report, error) {
	root, match, err := query.prepare()
	if err != nil {
		return Report{}, err
	}
	if reader == nil || id == 0 {
		return Report{}, fmt.Errorf("search requires a filesystem context")
	}
	if namespace != HostNamespace && namespace != Plan9Namespace {
		return Report{}, fmt.Errorf("unknown search namespace policy %d", namespace)
	}
	w := walker{reader: reader, id: id, namespace: namespace, query: query, match: match, budget: budget}
	info, err := w.validateRoot(root)
	if err != nil {
		return w.report, err
	}
	err = w.walk(root, info, nil)
	w.report.Complete = err == nil && w.report.Limit == "" && w.report.ErrorCount == 0 && w.report.CycleSkips == 0
	return w.report, err
}

type walker struct {
	reader    Reader
	id        ContextID
	namespace Namespace
	query     Query
	match     func(string) bool
	budget    limits
	report    Report
	stopped   bool
}

func (w *walker) excludes(absolute string) bool {
	return !w.query.IncludeSystemTrees && w.namespace.excludes(absolute)
}

func (w *walker) validateRoot(root string) (fs.FileInfo, error) {
	if w.excludes(root) {
		return nil, fmt.Errorf("search root %q is excluded; enable system and device trees to search it", root)
	}
	var info fs.FileInfo
	// Check intermediate components too, so a root below a symlink
	// does not silently redirect the search.
	name := ""
	for component := range strings.SplitSeq(relativePath(root), "/") {
		name = path.Join(name, component)
		current, err := w.reader.Lstat(name)
		if err != nil {
			return nil, fmt.Errorf("inspect search root component %q: %w", name, err)
		}
		if !current.IsDir() {
			return nil, fmt.Errorf("search root component %q must be a directory: %w", name, fs.ErrInvalid)
		}
		info = current
	}
	return info, nil
}

type directory struct {
	path string
	info fs.FileInfo
}

func (w *walker) walk(dir string, info fs.FileInfo, ancestors []fs.FileInfo) error {
	for _, ancestor := range ancestors {
		if sameDirectory(info, ancestor) {
			w.report.CycleSkips++
			return nil
		}
	}
	if len(ancestors) > w.budget.depth {
		w.limit("depth", false)
		return nil
	}
	if w.report.ScannedDirectories >= w.budget.directories {
		w.limit("directories", true)
		return nil
	}
	ancestors = append(ancestors, info)
	w.report.ScannedDirectories++
	var children []directory
	seen := make(map[string]struct{})
	err := w.enumerate(dir, info, func(entry fs.DirEntry) bool {
		child := w.inspect(dir, entry.Name(), seen)
		if child.info != nil {
			children = append(children, child)
		}
		return !w.stopped
	})
	if err != nil {
		if len(ancestors) == 1 {
			return fmt.Errorf("enumerate search root %q: %w", dir, err)
		}
		w.issue(dir, err)
	}
	for _, child := range children {
		if w.stopped {
			break
		}
		// A descendant may have disappeared or changed since enumeration.
		current, err := w.reader.Lstat(relativePath(child.path))
		if err != nil {
			w.issue(child.path, err)
			continue
		}
		if !current.IsDir() || directoryChanged(child.info, current) {
			w.issue(child.path, fmt.Errorf("directory changed during search"))
			continue
		}
		if err := w.walk(child.path, current, ancestors); err != nil {
			return err
		}
	}
	return nil
}

func (w *walker) inspect(dir, name string, seen map[string]struct{}) directory {
	if w.report.ScannedEntries >= w.budget.entries {
		w.limit("entries", true)
		return directory{}
	}
	w.report.ScannedEntries++
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "/\x00") {
		w.issue(dir, fmt.Errorf("invalid directory entry name %q", name))
		return directory{}
	}
	if _, duplicate := seen[name]; duplicate {
		return directory{}
	}
	seen[name] = struct{}{}
	if !w.query.IncludeHidden && strings.HasPrefix(name, ".") {
		return directory{}
	}
	fullPath := path.Join(dir, name)
	if w.excludes(fullPath) {
		w.report.PolicySkips++
		return directory{}
	}
	// Resolve through the namespace once per name. A union may enumerate
	// a shadowed entry before its visible counterpart, even across batches.
	info, err := w.reader.Lstat(relativePath(fullPath))
	if err != nil {
		w.issue(fullPath, err)
		return directory{}
	}
	isDir := info.IsDir()
	if ((isDir && w.query.IncludeDirectories) || (!isDir && w.query.IncludeFiles)) && w.match(name) {
		if len(w.report.Results) >= w.budget.results {
			w.limit("results", true)
			return directory{}
		}
		w.report.Results = append(w.report.Results, Result{ContextID: w.id, FullPath: fullPath, Info: info})
	}
	if isDir && w.query.Recursive {
		return directory{fullPath, info}
	}
	return directory{}
}

func (w *walker) issue(path string, err error) {
	w.report.ErrorCount++
	if len(w.report.Issues) < maxErrorDetails {
		w.report.Issues = append(w.report.Issues, Issue{Path: path, Err: err})
	}
}

func (w *walker) limit(name string, stop bool) {
	if w.report.Limit == "" || stop {
		w.report.Limit = name
	}
	w.stopped = stop
}

func directoryChanged(expected, current fs.FileInfo) bool {
	return sameDirectory(expected, expected) && sameDirectory(current, current) && !sameDirectory(expected, current)
}

func (w *walker) enumerate(dir string, expected fs.FileInfo, visit func(fs.DirEntry) bool) (err error) {
	name := relativePath(dir)
	if opener, ok := w.reader.(directoryOpener); ok {
		file, err := opener.OpenDirectory(name)
		if err != nil && !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
		if err == nil {
			return enumerateOpen(file, expected, visit)
		}
	}
	entries, err := w.reader.ReadDir(name)
	for _, entry := range entries {
		if !visit(entry) {
			break
		}
	}
	return err
}

func enumerateOpen(file fs.ReadDirFile, expected fs.FileInfo, visit func(fs.DirEntry) bool) (err error) {
	defer func() { err = errors.Join(err, file.Close()) }()
	current, err := file.Stat()
	if err != nil {
		return err
	}
	if !current.IsDir() || directoryChanged(expected, current) {
		return fmt.Errorf("directory changed before enumeration")
	}
	for {
		entries, err := file.ReadDir(directoryBatch)
		for _, entry := range entries {
			if !visit(entry) {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return io.ErrNoProgress
		}
	}
}
