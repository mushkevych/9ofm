package model

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRenamePathPreservesEntries(t *testing.T) {
	root := t.TempDir()
	source, occupied := filepath.Join(root, "source"), filepath.Join(root, "occupied")
	for path, content := range map[string]string{source: "source data", occupied: "destination data"} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("%s = %q, %v", path, data, err)
		}
	}

	if err := RenamePath(source, root+"/./source"); err != nil {
		t.Fatal(err)
	}
	check(source, "source data")
	if err := RenamePath(source, occupied); err == nil {
		t.Fatal("rename replaced an existing destination")
	}
	check(source, "source data")
	check(occupied, "destination data")

	missingParent := filepath.Join(root, "missing", "entry")
	if err := RenamePath(source, missingParent); err == nil {
		t.Fatal("rename succeeded with an unavailable destination")
	}
	check(source, "source data")

	renamed := filepath.Join(root, "renamed")
	if err := RenamePath(source, renamed); err != nil {
		t.Fatal(err)
	}
	check(renamed, "source data")
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("old source survived rename: %v", err)
	}

	subdir := filepath.Join(root, "other")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(subdir, "renamed")
	err := RenamePath(renamed, target)
	if runtime.GOOS == "plan9" {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("cross-directory move = %v, want unsupported", err)
		}
		check(renamed, "source data")
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Fatalf("refused move created a destination: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	check(target, "source data")
	if _, err := os.Lstat(renamed); !os.IsNotExist(err) {
		t.Fatalf("old source survived move: %v", err)
	}
}
