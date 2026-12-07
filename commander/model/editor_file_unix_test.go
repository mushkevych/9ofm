//go:build darwin || linux

package model

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func openTestEditor(t *testing.T, name string, data string) *EditorFile {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o640); err != nil {
		t.Fatal(err)
	}
	session := NewLocalFilesystemSession()
	file, opened, err := session.OpenEditorFile(name, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	if file.SaveUnavailable() != nil {
		t.Fatalf("temporary filesystem does not support save: %v", file.SaveUnavailable())
	}
	if string(opened) != data {
		t.Fatalf("read %q, want %q", opened, data)
	}
	return file
}

func TestEditorFileSavesAndUpdatesBaseline(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source")
	file := openTestEditor(t, name, "original\r\n")
	before, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"\t日本語\r\n", "no final newline", ""} {
		if err := file.Save([]byte(text)); err != nil {
			t.Fatalf("save %q: %v", text, err)
		}
		assertSavedBytes(t, name, text)
	}
	after, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	a, b := before.Sys().(*syscall.Stat_t), after.Sys().(*syscall.Stat_t)
	if after.Mode().Perm() != before.Mode().Perm() || a.Uid != b.Uid || a.Gid != b.Gid {
		t.Fatalf("metadata changed from mode %v, uid %d, gid %d to mode %v, uid %d, gid %d",
			before.Mode(), a.Uid, a.Gid, after.Mode(), b.Uid, b.Gid)
	}
}

func TestEditorFileDetectsExternalChanges(t *testing.T) {
	for _, scenario := range []string{"contents", "replacement", "parent"} {
		t.Run(scenario, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "dir")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(dir, "source")
			file := openTestEditor(t, name, "original")
			want := "original"
			switch scenario {
			case "contents":
				before, err := os.Stat(name)
				if err != nil {
					t.Fatal(err)
				}
				want = "external"
				if err := os.WriteFile(name, []byte(want), 0o640); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(name, before.ModTime(), before.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "replacement":
				if err := os.Rename(name, name+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(want), 0o640); err != nil {
					t.Fatal(err)
				}
			case "parent":
				if err := os.Rename(dir, dir+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(want), 0o640); err != nil {
					t.Fatal(err)
				}
			}
			if err := file.Save([]byte("my edit")); !errors.Is(err, ErrSaveConflict) {
				t.Fatalf("expected conflict, got %v", err)
			}
			assertSavedBytes(t, name, want)
			if scenario == "parent" {
				assertSavedBytes(t, filepath.Join(dir+".old", "source"), "original")
			}
		})
	}
}

func TestEditorFileFailureCleansStagingFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source")
	file := openTestEditor(t, name, "original")
	data := []byte("my edit")
	if err := file.save(data, func(temp *os.File, data []byte) (int, error) {
		return temp.Write(data[:1])
	}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("expected short write, got %v", err)
	}
	assertSavedBytes(t, name, "original")
	assertNoStagingFile(t, name)
	if err := file.save(data, func(temp *os.File, data []byte) (int, error) {
		n, err := temp.Write(data)
		if err != nil {
			return n, err
		}
		return n, os.WriteFile(name, []byte("external"), 0o640)
	}); !errors.Is(err, ErrSaveConflict) {
		t.Fatalf("expected conflict after staging, got %v", err)
	}
	assertSavedBytes(t, name, "external")
	assertNoStagingFile(t, name)
}

func TestEditorFileRefusesHardLinks(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "source")
	if err := os.WriteFile(name, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(name, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	file, _, err := NewLocalFilesystemSession().OpenEditorFile(name, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Save([]byte("new")); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("expected save to refuse a multiply linked file, got %v", err)
	}
	assertSavedBytes(t, name, "old")
	assertSavedBytes(t, filepath.Join(dir, "alias"), "old")
}

func assertSavedBytes(t *testing.T, name, want string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil || string(data) != want {
		t.Fatalf("%s contains %q, %v; want %q", name, data, err, want)
	}
}

func assertNoStagingFile(t *testing.T, name string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(filepath.Dir(name), ".9ofm-save-*"))
	if err != nil || len(paths) != 0 {
		t.Fatalf("staging files left behind: %v, %v", paths, err)
	}
}

func TestEditorFileRefusesAdditionalExtendedAttributes(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(name, []byte("original"), 0o640); err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	attrErr := unix.Fsetxattr(int(source.Fd()), "user.9ofm-test", []byte("metadata"), 0)
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if errors.Is(attrErr, unix.ENOTSUP) {
		t.Skip("test filesystem does not support extended attributes")
	}
	if attrErr != nil {
		t.Fatal(attrErr)
	}
	file, _, err := NewLocalFilesystemSession().OpenEditorFile(name, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Save([]byte("edited")); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("expected safe refusal, got %v", err)
	}
	assertSavedBytes(t, name, "original")
}
