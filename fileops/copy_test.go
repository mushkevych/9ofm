package fileops

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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
			if err := copyPath(tc.from, destination); err != nil {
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
			if err := copyPath(tc.from, destination); err == nil {
				t.Fatal("expected existing destination to be rejected")
			}
			if data, err := os.ReadFile(copied); err != nil || string(data) != "keep me" {
				t.Fatalf("existing destination changed: %q, %v", data, err)
			}
		})
	}

	inside := filepath.Join(nested, "recursive")
	if err := copyPath(source, inside); err == nil {
		t.Fatal("expected destination within source to be rejected")
	}
	if _, err := os.Stat(inside); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected destination after rejected copy: %v", err)
	}
}

func TestCopyCleanupLeavesForeignEntries(t *testing.T) {
	var created copyArtifacts
	root := filepath.Join(t.TempDir(), "destination")
	parent, err := created.makeDirectory(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"owned", "replaced"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("copy data"), 0600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		created.add(path, info, parent)
	}
	replacement := filepath.Join(root, "replaced")
	displaced := filepath.Join(root, "displaced")
	if err := os.Rename(replacement, displaced); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{replacement, filepath.Join(root, "foreign")} {
		if err := os.WriteFile(path, []byte("other data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	retained, err := created.remove()
	if err == nil || len(retained) != 2 || retained[0] != replacement || retained[1] != root {
		t.Fatalf("cleanup retained %v, error %v", retained, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "owned")); !os.IsNotExist(err) {
		t.Fatalf("cleanup left an owned entry: %v", err)
	}
	for _, path := range []string{replacement, displaced, filepath.Join(root, "foreign")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("cleanup removed %q: %v", path, err)
		}
	}
}

func TestCopyPathFailureCleansPartialTree(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("symlink fixture requires a Unix filesystem")
	}
	root := t.TempDir()
	source, destination := filepath.Join(root, "source"), filepath.Join(root, "destination")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(source, "a-entry")
	if err := os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(original, filepath.Join(source, "z-link")); err != nil {
		t.Fatal(err)
	}
	if err := copyPath(source, destination); err == nil {
		t.Fatal("expected copy to fail on symlink")
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("partial destination remains: %v", err)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "original" {
		t.Fatalf("copy changed the original: %q, %v", data, err)
	}
}

func copyPath(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	_, err = Copy(context.Background(), Request{from, to, info})
	return err
}
