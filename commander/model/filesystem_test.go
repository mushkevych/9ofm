package model

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyPath(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	nested := filepath.Join(source, "nested")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "sample")
	if err := os.WriteFile(file, []byte("sample data"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		from string
		read string
	}{
		{name: "file", from: file},
		{name: "directory", from: source, read: filepath.Join("nested", "sample")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destination := filepath.Join(root, tc.name)
			if err := CopyPath(tc.from, destination); err != nil {
				t.Fatal(err)
			}
			if tc.name == "directory" {
				info, err := os.Stat(destination)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0700 {
					t.Fatalf("private directory copied with mode %o", info.Mode().Perm())
				}
			}
			copied := filepath.Join(destination, tc.read)
			if data, err := os.ReadFile(copied); err != nil || string(data) != "sample data" {
				t.Fatalf("unexpected copied data: %q, %v", data, err)
			}
			if err := os.WriteFile(copied, []byte("keep me"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := CopyPath(tc.from, destination); err == nil {
				t.Fatal("expected existing destination to be rejected")
			}
			if data, err := os.ReadFile(copied); err != nil || string(data) != "keep me" {
				t.Fatalf("existing destination changed: %q, %v", data, err)
			}
		})
	}

	inside := filepath.Join(nested, "recursive")
	if err := CopyPath(source, inside); err == nil {
		t.Fatal("expected destination within source to be rejected")
	}
	if _, err := os.Stat(inside); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected destination after rejected copy: %v", err)
	}
}

func TestReadFileTreeReportsMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := ReadFileTree(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected missing directory error, got %v", err)
	}
}
