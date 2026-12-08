package model

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/mushkevych/9ofm/filesearch"
)

func TestFilesystemSearchKeepsContextIdentity(t *testing.T) {
	query := filesearch.Query{Root: "/", Pattern: "*", IncludeFiles: true}
	tree := fstest.MapFS{"same": {}}
	first := NewReadOnlyFilesystemSession(tree)
	second := NewReadOnlyFilesystemSession(tree)
	search := func(session FilesystemSession) filesearch.Result {
		t.Helper()
		report, err := session.Search(query)
		if err != nil || len(report.Results) != 1 {
			t.Fatalf("search = %+v, %v", report, err)
		}
		return report.Results[0]
	}
	a, b, repeat := search(first), search(second), search(first)
	if a.FullPath != "/same" || a.FullPath != b.FullPath || a.ContextID == 0 ||
		a.ContextID == b.ContextID || a.ContextID != repeat.ContextID {
		t.Fatalf("path or identity changed across searches: %+v, %+v, %+v", a, b, repeat)
	}
}

func TestLocalFilesystemSearch(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "match.go")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	report, err := NewLocalFilesystemSession().Search(filesearch.Query{
		Root: dir, Pattern: "*.go", IncludeFiles: true,
	})
	if err != nil || !report.Complete || len(report.Results) != 1 || report.Results[0].FullPath != path {
		t.Fatalf("local search: %+v, %v", report, err)
	}
}
