//go:build !plan9

package filesearch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSearchDoesNotFollowSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "private"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	tree := testReader{os.DirFS(root)}
	query := recursiveQuery()
	report, err := Search(tree, 1, HostNamespace, query)
	if err != nil || !report.Complete || !slices.Equal(resultPaths(report), []string{"/link"}) {
		t.Fatalf("symlink search: %+v, %v", report, err)
	}
	for _, root := range []string{"/link", "/link/nested"} {
		query.Root = root
		if report, err := Search(tree, 1, HostNamespace, query); err == nil || report.Complete {
			t.Fatalf("accepted symlink root %q: %+v, %v", root, report, err)
		}
	}
}
