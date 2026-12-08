package filesearch

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

type controlledTree struct {
	testReader
	stat func(string) (fs.FileInfo, error)
	list func(string) ([]fs.DirEntry, error)
}

func (tree controlledTree) Lstat(name string) (fs.FileInfo, error) {
	if tree.stat != nil {
		return tree.stat(name)
	}
	return tree.testReader.Lstat(name)
}

func (tree controlledTree) ReadDir(name string) ([]fs.DirEntry, error) {
	if tree.list != nil {
		return tree.list(name)
	}
	return tree.testReader.ReadDir(name)
}

func recursiveQuery() Query {
	return Query{Root: "/", Pattern: "*", Recursive: true, IncludeFiles: true, IncludeDirectories: true, IncludeHidden: true}
}

func resultPaths(report Report) []string {
	var paths []string
	for _, result := range report.Results {
		paths = append(paths, result.FullPath)
	}
	slices.Sort(paths)
	return paths
}

func TestSearchPlan9SystemTrees(t *testing.T) {
	base := testReader{fstest.MapFS{
		"dev/console": {}, "developer/ok": {}, "net.alt/tcp": {}, "net.alt-not/ok": {},
		"usr/dev/ok": {}, "sys/source": {}, "mnt/share/ok": {},
	}}
	var enumerated []string
	tree := controlledTree{testReader: base, list: func(name string) ([]fs.DirEntry, error) {
		enumerated = append(enumerated, name)
		return base.ReadDir(name)
	}}
	query := recursiveQuery()
	report, err := Search(tree, 1, Plan9Namespace, query)
	want := []string{"/developer", "/developer/ok", "/mnt", "/mnt/share", "/mnt/share/ok",
		"/net.alt-not", "/net.alt-not/ok", "/sys", "/sys/source", "/usr", "/usr/dev", "/usr/dev/ok"}
	if err != nil || !report.Complete || report.PolicySkips != 2 ||
		!slices.Equal(resultPaths(report), want) || slices.Contains(enumerated, "dev") ||
		slices.Contains(enumerated, "net.alt") {
		t.Fatalf("unexpected policy traversal: %+v, %v, read %q", report, err, enumerated)
	}
	query.Root = "/dev"
	enumerated = nil
	if _, err := Search(tree, 1, Plan9Namespace, query); err == nil || len(enumerated) != 0 {
		t.Fatalf("excluded root: err %v, read %q", err, enumerated)
	}
	query.IncludeSystemTrees = true
	report, err = Search(tree, 1, Plan9Namespace, query)
	if err != nil || !report.Complete || !slices.Equal(resultPaths(report), []string{"/dev/console"}) {
		t.Fatalf("opt-in search: %+v, %v", report, err)
	}
}

func TestSearchUnionAndAncestorIdentity(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "shared")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	sharedInfo, err := os.Stat(shared)
	if err != nil {
		t.Fatal(err)
	}
	base := testReader{fstest.MapFS{"alias-a/file": {}, "alias-a/loop": {}, "alias-b/file": {}}}
	tree := controlledTree{testReader: base, stat: func(name string) (fs.FileInfo, error) {
		switch name {
		case ".", "alias-a/loop":
			return rootInfo, nil
		case "alias-a", "alias-b":
			return sharedInfo, nil
		default:
			return base.Lstat(name)
		}
	}, list: func(name string) ([]fs.DirEntry, error) {
		if name == "alias-a/loop" {
			t.Fatal("cycle was enumerated")
		}
		entries, err := base.ReadDir(name)
		if name == "." {
			// Simulate a shadowed, nonadjacent duplicate.
			entries = append(entries, entries[0])
		}
		return entries, err
	}}
	report, err := Search(tree, 1, HostNamespace, recursiveQuery())
	want := []string{"/alias-a", "/alias-a/file", "/alias-a/loop", "/alias-b", "/alias-b/file"}
	if err != nil || report.Complete || report.CycleSkips != 1 || !slices.Equal(resultPaths(report), want) {
		t.Fatalf("union search: %+v, %v", report, err)
	}
}

func TestSearchDescendantFailuresKeepOtherResults(t *testing.T) {
	entries := fstest.MapFS{"denied/hidden": {}, "vanished/child": {}, "visible/ok": {}}
	for i := range maxErrorDetails + 5 {
		entries[fmt.Sprintf("missing-%03d", i)] = &fstest.MapFile{}
	}
	base := testReader{entries}
	tree := controlledTree{testReader: base, list: func(name string) ([]fs.DirEntry, error) {
		if name == "denied" {
			return nil, fs.ErrPermission
		}
		return base.ReadDir(name)
	}, stat: func(name string) (fs.FileInfo, error) {
		if strings.HasPrefix(name, "missing-") {
			return nil, fs.ErrNotExist
		}
		return base.Lstat(name)
	}}
	// The directory disappears after its metadata is captured.
	stat := tree.stat
	seen := false
	tree.stat = func(name string) (fs.FileInfo, error) {
		if name == "vanished" {
			if seen {
				return nil, fs.ErrNotExist
			}
			seen = true
		}
		return stat(name)
	}
	report, err := Search(tree, 1, HostNamespace, recursiveQuery())
	if err != nil || report.Complete || report.ErrorCount != maxErrorDetails+7 ||
		len(report.Issues) != maxErrorDetails || !slices.Contains(resultPaths(report), "/visible/ok") {
		t.Fatalf("partial search: %+v, %v", report, err)
	}
}

func TestSearchLimits(t *testing.T) {
	tree := testReader{fstest.MapFS{"a/b/c/d": {}, "z": {}}}
	for _, tc := range []struct {
		limit  string
		budget limits
	}{
		{"depth", limits{depth: 1, entries: 100, directories: 100, results: 100}},
		{"entries", limits{depth: 100, entries: 2, directories: 100, results: 100}},
		{"directories", limits{depth: 100, entries: 100, directories: 1, results: 100}},
		{"results", limits{depth: 100, entries: 100, directories: 100, results: 1}},
	} {
		t.Run(tc.limit, func(t *testing.T) {
			query := recursiveQuery()
			if tc.limit == "entries" {
				query.Pattern = "no-matches"
			}
			report, err := search(tree, 1, HostNamespace, query, tc.budget)
			if err != nil || report.Complete || report.Limit != tc.limit ||
				report.ScannedEntries > tc.budget.entries || report.ScannedDirectories > tc.budget.directories ||
				len(report.Results) > tc.budget.results {
				t.Fatalf("limit search: %+v, %v", report, err)
			}
		})
	}
}

type batchedTree struct {
	testReader
	reads, closes int
}

func (tree *batchedTree) OpenDirectory(name string) (fs.ReadDirFile, error) {
	file, err := tree.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &countedDirectory{ReadDirFile: file.(fs.ReadDirFile), tree: tree}, nil
}

func (*batchedTree) ReadDir(string) ([]fs.DirEntry, error) {
	return nil, errors.New("unexpected unbounded read")
}

type countedDirectory struct {
	fs.ReadDirFile
	tree *batchedTree
}

func (f *countedDirectory) ReadDir(n int) ([]fs.DirEntry, error) {
	if n != directoryBatch {
		return nil, fmt.Errorf("unexpected batch size %d", n)
	}
	f.tree.reads++
	return f.ReadDirFile.ReadDir(n)
}

func (f *countedDirectory) Close() error {
	f.tree.closes++
	return f.ReadDirFile.Close()
}

func TestSearchStopsReadingAtEntryLimit(t *testing.T) {
	entries := fstest.MapFS{}
	for i := range directoryBatch * 3 {
		entries[path.Join(fmt.Sprintf("name%03d", i))] = &fstest.MapFile{}
	}
	tree := &batchedTree{testReader: testReader{entries}}
	report, err := search(tree, 1, HostNamespace, recursiveQuery(), limits{
		depth: 1, entries: directoryBatch + 1, directories: 1, results: directoryBatch * 3,
	})
	if err != nil || report.Limit != "entries" || report.ScannedEntries != directoryBatch+1 ||
		tree.reads != 2 || tree.closes != 1 {
		t.Fatalf("batched search: %+v, %v, read %d, closed %d", report, err, tree.reads, tree.closes)
	}
}

func TestSearchRejectsUnreadableRoot(t *testing.T) {
	base := testReader{fstest.MapFS{}}
	tree := controlledTree{testReader: base, list: func(string) ([]fs.DirEntry, error) {
		return nil, io.ErrUnexpectedEOF
	}}
	report, err := Search(tree, 1, HostNamespace, recursiveQuery())
	if !errors.Is(err, io.ErrUnexpectedEOF) || report.Complete {
		t.Fatalf("unreadable root: %+v, %v", report, err)
	}
}
