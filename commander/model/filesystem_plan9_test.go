package model

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCopyPathThroughBind(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	nested := filepath.Join(source, "nested")
	alias := filepath.Join(root, "alias")
	for _, dir := range []string{nested, alias} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Bind(nested, alias, syscall.MREPL|syscall.MCREATE); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", alias); err != nil {
			t.Error(err)
		}
	})

	if err := os.WriteFile(filepath.Join(source, "first"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(alias, "copy")
	if err := CopyPath(source, destination); err == nil || !strings.Contains(err.Error(), "reaches its destination") {
		t.Fatalf("expected copy to detect its destination through the bind, got %v", err)
	}
	if _, err := os.Stat(destination); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("incomplete destination remains: %v", err)
	}
}

func TestCopyPathFromUnion(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "base")
	front := filepath.Join(root, "front")
	for _, dir := range []string{base, front} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "shared"), []byte(filepath.Base(dir)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Bind(front, base, syscall.MBEFORE); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", base); err != nil {
			t.Error(err)
		}
	})

	destination := filepath.Join(root, "copy")
	if err := CopyPath(base, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "shared"))
	if err != nil || string(data) != "front" {
		t.Fatalf("copied %q from union, want front: %v", data, err)
	}
}

func TestReadFileTreeRequiresNamespacePath(t *testing.T) {
	if _, err := ReadFileTree("#c"); err == nil || !strings.Contains(err.Error(), "under /") {
		t.Fatalf("expected a namespace path error, got %v", err)
	}
}
