package filesearch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

type testReader struct{ fs.FS }

func (r testReader) Lstat(name string) (fs.FileInfo, error)     { return fs.Lstat(r.FS, name) }
func (r testReader) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(r.FS, name) }

func TestSearchMatchesBasenames(t *testing.T) {
	tree := testReader{fstest.MapFS{
		"first/duplicate.go":  {},
		"second/duplicate.go": {},
		"pkg.go/readme":       {},
		".hidden/secret.go":   {},
		".local.go":           {},
		"ÉTUDE.Go":            {},
		"Τελικός.TXT":         {},
	}}
	for _, tc := range []struct {
		name                                      string
		pattern                                   string
		mode                                      MatchMode
		recursive, sensitive, files, dirs, hidden bool
		want                                      []string
	}{
		{"glob", "*.go", MatchGlob, true, true, true, true, false,
			[]string{"/first/duplicate.go", "/pkg.go", "/second/duplicate.go"}},
		{"nonrecursive", "*.go", MatchGlob, false, true, true, true, false, []string{"/pkg.go"}},
		{"literal filename", "plicat", MatchLiteral, true, true, true, false, false,
			[]string{"/first/duplicate.go", "/second/duplicate.go"}},
		{"directory only", ".go", MatchLiteral, true, true, false, true, false, []string{"/pkg.go"}},
		{"include hidden", "*.go", MatchGlob, true, true, true, false, true,
			[]string{"/.hidden/secret.go", "/.local.go", "/first/duplicate.go", "/second/duplicate.go"}},
		{"regex basename", `^(duplicate\.go|pkg\.go)$`, MatchRegex, true, true, true, false, false,
			[]string{"/first/duplicate.go", "/second/duplicate.go"}},
		{"case-sensitive literal", "étude", MatchLiteral, true, true, true, false, false, nil},
		{"Unicode literal", "étude", MatchLiteral, true, false, true, false, false, []string{"/ÉTUDE.Go"}},
		{"Unicode glob class", "[À-Ø]*.gO", MatchGlob, true, false, true, false, false, []string{"/ÉTUDE.Go"}},
		{"Unicode regex folding", `σ\.txt$`, MatchRegex, true, false, true, false, false, []string{"/Τελικός.TXT"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := Search(tree, 5, HostNamespace, Query{
				Root: "/", Pattern: tc.pattern, Mode: tc.mode, Recursive: tc.recursive,
				CaseSensitive: tc.sensitive, IncludeFiles: tc.files, IncludeDirectories: tc.dirs,
				IncludeHidden: tc.hidden,
			})
			if err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, result := range report.Results {
				if result.ContextID != 5 || result.Info == nil {
					t.Fatalf("result lost its context or metadata: %+v", result)
				}
				paths = append(paths, result.FullPath)
			}
			slices.Sort(paths)
			slices.Sort(tc.want)
			if !slices.Equal(paths, tc.want) {
				t.Fatalf("paths = %q; want %q", paths, tc.want)
			}
		})
	}
}

func TestSearchExplicitHiddenRoot(t *testing.T) {
	tree := testReader{fstest.MapFS{".root/子.go": {}, ".root/.private/secret.go": {}, ".root/sibling.go": {}}}
	report, err := Search(tree, 1, HostNamespace, Query{
		Root: "/.root/", Pattern: "*", Recursive: true, IncludeFiles: true, IncludeDirectories: true,
	})
	if err != nil || len(report.Results) != 2 || report.Results[0].FullPath != "/.root/sibling.go" || report.Results[1].FullPath != "/.root/子.go" {
		t.Fatalf("search hidden root = %+v, %v", report, err)
	}
}

func TestSearchNativeDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "名前.go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Search(testReader{os.DirFS(root)}, 1, HostNamespace, Query{
		Root: "/", Pattern: "*.go", Recursive: true, CaseSensitive: true, IncludeFiles: true,
	})
	if err != nil || len(report.Results) != 1 || report.Results[0].FullPath != "/nested/名前.go" {
		t.Fatalf("native search = %+v, %v", report, err)
	}
}

type unreadableTree struct{ touched bool }

func (r *unreadableTree) Lstat(string) (fs.FileInfo, error) {
	r.touched = true
	return nil, fs.ErrPermission
}
func (r *unreadableTree) ReadDir(string) ([]fs.DirEntry, error) {
	r.touched = true
	return nil, fs.ErrPermission
}

func TestSearchValidatesBeforeFilesystemAccess(t *testing.T) {
	for _, query := range []Query{
		{Root: "/", Pattern: "*[", IncludeFiles: true},
		{Root: "/", Pattern: "abc\\", IncludeFiles: true},
		{Root: "/", Pattern: "(", Mode: MatchRegex, IncludeFiles: true},
		{Root: "/", Pattern: "*", Mode: MatchMode(99), IncludeFiles: true},
		{Root: "/", Pattern: "*"},
		{Root: "/", IncludeFiles: true},
		{Root: "relative", Pattern: "*", IncludeFiles: true},
	} {
		tree := &unreadableTree{}
		if report, err := Search(tree, 1, HostNamespace, query); err == nil || tree.touched || len(report.Results) != 0 {
			t.Errorf("search with invalid query %+v = %v, %v; accessed filesystem = %t", query, report, err, tree.touched)
		}
	}
}

func TestSearchRejectsFileAndMissingRoots(t *testing.T) {
	tree := testReader{fstest.MapFS{"file": {}}}
	for _, tc := range []struct {
		root string
		want error
	}{
		{"/file", fs.ErrInvalid},
		{"/missing", fs.ErrNotExist},
	} {
		_, err := Search(tree, 1, HostNamespace, Query{Root: tc.root, Pattern: "*", IncludeFiles: true})
		if !errors.Is(err, tc.want) {
			t.Errorf("search root %q: %v; want %v", tc.root, err, tc.want)
		}
	}
}
