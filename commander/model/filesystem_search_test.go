package model

import (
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
		results, err := session.Search(query)
		if err != nil || len(results) != 1 {
			t.Fatalf("search = %+v, %v", results, err)
		}
		return results[0]
	}
	a, b, repeat := search(first), search(second), search(first)
	if a.FullPath != "/same" || a.FullPath != b.FullPath || a.ContextID == 0 ||
		a.ContextID == b.ContextID || a.ContextID != repeat.ContextID {
		t.Fatalf("path or identity changed across searches: %+v, %+v, %+v", a, b, repeat)
	}
}
