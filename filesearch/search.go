package filesearch

import (
	"context"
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

type Progress struct {
	RootReady          bool
	Matches            int
	ScannedEntries     int
	ScannedDirectories int
	PolicySkips        int
	CycleSkips         int
	ErrorCount         int
	// Limit names the limit that stopped traversal or, otherwise, pruned a subtree.
	Limit string
}

type Report struct {
	Progress
	Results []Result
	Issues  []Issue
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
	var results []Result
	report, err := walkSearch(context.Background(), reader, id, namespace, query, budget, func(result Result) error {
		results = append(results, result)
		return nil
	}, nil)
	report.Results = results
	return report, err
}

// Walk streams matches and reports counters without retaining result rows.
// Callbacks run on the calling goroutine. Cancellation is checked between
// filesystem calls; it cannot interrupt a backend call already in progress.
func Walk(ctx context.Context, reader Reader, id ContextID, namespace Namespace, query Query,
	emit func(Result) error, progress func(Progress)) (Report, error) {
	return walkSearch(ctx, reader, id, namespace, query, defaultLimits, emit, progress)
}

func walkSearch(ctx context.Context, reader Reader, id ContextID, namespace Namespace, query Query,
	budget limits, emit func(Result) error, progress func(Progress)) (Report, error) {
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
	w := walker{ctx: ctx, emit: emit, progress: progress, reader: reader, id: id, namespace: namespace, query: query, match: match, budget: budget}
	info, err := w.validateRoot(root)
	if err != nil {
		return w.report, errors.Join(ctx.Err(), err)
	}
	err = w.walk(root, info, nil)
	err = errors.Join(ctx.Err(), w.emitErr, err)
	w.report.Complete = err == nil && w.report.Limit == "" && w.report.ErrorCount == 0 && w.report.CycleSkips == 0
	return w.report, err
}

type walker struct {
	ctx       context.Context
	emit      func(Result) error
	progress  func(Progress)
	emitErr   error
	reader    Reader
	id        ContextID
	namespace Namespace
	query     Query
	match     func(string) bool
	budget    limits
	report    Report
	stopped   bool
}

func (w *walker) publishProgress() {
	if w.progress != nil {
		w.progress(w.report.Progress)
	}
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
		if err := w.ctx.Err(); err != nil {
			return nil, err
		}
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
	if err := w.ctx.Err(); err != nil {
		return err
	}
	for _, ancestor := range ancestors {
		if sameFile(info, ancestor) {
			w.report.CycleSkips++
			w.publishProgress()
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
	w.publishProgress()
	var children []directory
	seen := make(map[string]struct{})
	ready := func() {
		if len(ancestors) == 1 && !w.report.RootReady {
			w.report.RootReady = true
			w.publishProgress()
		}
	}
	err := w.enumerate(dir, info, ready, func(entry fs.DirEntry) bool {
		if w.ctx.Err() != nil {
			return false
		}
		child := w.inspect(dir, entry.Name(), seen)
		if child.info != nil {
			children = append(children, child)
		}
		return !w.stopped && w.ctx.Err() == nil
	})
	if w.ctx.Err() != nil {
		return w.ctx.Err()
	}
	if err != nil {
		if len(ancestors) == 1 {
			return fmt.Errorf("enumerate search root %q: %w", dir, err)
		}
		w.issue(dir, err)
	}
	for _, child := range children {
		if w.stopped || w.ctx.Err() != nil {
			break
		}
		// A descendant may have disappeared or changed since enumeration.
		current, err := w.reader.Lstat(relativePath(child.path))
		if err != nil {
			w.issue(child.path, err)
			continue
		}
		if !current.IsDir() || identityChanged(child.info, current) {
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
	w.publishProgress()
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
		w.publishProgress()
		return directory{}
	}
	// Resolve through the namespace once per name. A union may enumerate
	// a shadowed entry before its visible counterpart, even across batches.
	info, err := w.reader.Lstat(relativePath(fullPath))
	if err != nil {
		w.issue(fullPath, err)
		return directory{}
	}
	if w.ctx.Err() != nil {
		return directory{}
	}
	isDir := info.IsDir()
	if ((isDir && w.query.IncludeDirectories) || (!isDir && w.query.IncludeFiles)) && w.match(name) {
		if w.report.Matches >= w.budget.results {
			w.limit("results", true)
			return directory{}
		}
		if w.emit != nil {
			w.emitErr = w.emit(Result{ContextID: w.id, FullPath: fullPath, Info: info})
			if w.emitErr != nil {
				w.stopped = true
				return directory{}
			}
		}
		w.report.Matches++
		w.publishProgress()
	}
	if isDir && w.query.Recursive {
		return directory{fullPath, info}
	}
	return directory{}
}

func (w *walker) issue(path string, err error) {
	w.report.ErrorCount++
	w.publishProgress()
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

// MatchesSnapshot compares object identity when the backend provides it.
func (r Result) MatchesSnapshot(current fs.FileInfo) bool {
	expected := r.Info
	if expected.Mode().Type() != current.Mode().Type() {
		return false
	}
	if sameFile(expected, expected) && sameFile(current, current) {
		return sameFile(expected, current)
	}
	return expected.Mode() == current.Mode() && expected.Size() == current.Size() &&
		expected.ModTime().Equal(current.ModTime())
}

func identityChanged(expected, current fs.FileInfo) bool {
	return sameFile(expected, expected) && sameFile(current, current) && !sameFile(expected, current)
}

func (w *walker) enumerate(dir string, expected fs.FileInfo, ready func(), visit func(fs.DirEntry) bool) (err error) {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	name := relativePath(dir)
	if opener, ok := w.reader.(directoryOpener); ok {
		file, err := opener.OpenDirectory(name)
		if err != nil && !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
		if err == nil {
			return enumerateOpen(w.ctx, file, expected, ready, visit)
		}
	}
	if err := w.ctx.Err(); err != nil {
		return err
	}
	entries, err := w.reader.ReadDir(name)
	if err == nil {
		ready()
	}
	for _, entry := range entries {
		if !visit(entry) {
			break
		}
	}
	return err
}

func enumerateOpen(ctx context.Context, file fs.ReadDirFile, expected fs.FileInfo, ready func(), visit func(fs.DirEntry) bool) (err error) {
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := file.Stat()
	if err != nil {
		return err
	}
	if !current.IsDir() || identityChanged(expected, current) {
		return fmt.Errorf("directory changed before enumeration")
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := file.ReadDir(directoryBatch)
		if err == nil || errors.Is(err, io.EOF) {
			ready()
		}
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
