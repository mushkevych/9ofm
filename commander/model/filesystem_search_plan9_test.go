package model

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mushkevych/9ofm/filesearch"
)

func TestNativeSearchRamfsAndBinds(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command("/bin/ramfs", "-m", root)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("mount ramfs: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount("", root) })
	for _, dir := range []string{"upper", "upper/loop", "lower", "union", "alias"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string]string{
		"upper/duplicate": "top", "lower/duplicate": "shadowed", "lower/bottom": "bottom",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(from, to string, flags int) {
		t.Helper()
		from, to = filepath.Join(root, from), filepath.Join(root, to)
		if err := syscall.Bind(from, to, flags); err != nil {
			t.Fatalf("bind %s on %s: %v", from, to, err)
		}
		t.Cleanup(func() { _ = syscall.Unmount(from, to) })
	}
	bind("upper", "union", syscall.MREPL)
	bind("lower", "union", syscall.MAFTER)
	bind("upper", "alias", syscall.MREPL)
	bind("upper", "alias/loop", syscall.MREPL)

	session := NewLocalFilesystemSession()
	query := filesearch.Query{Root: filepath.Join(root, "union"), Pattern: "*", IncludeFiles: true}
	report, err := session.Search(query)
	if err != nil || !report.Complete || len(report.Results) != 2 || report.ErrorCount != 0 {
		t.Fatalf("union search: %+v, %v", report, err)
	}
	for _, result := range report.Results {
		if result.FullPath == filepath.Join(query.Root, "duplicate") && result.Info.Size() != 3 {
			t.Fatalf("resolved shadowed duplicate: %+v", result)
		}
	}

	query.Root = root
	query.Recursive = true
	report, err = session.Search(query)
	if err != nil || report.CycleSkips == 0 {
		t.Fatalf("ancestor cycle not detected: %+v, %v", report, err)
	}
	found := make(map[string]bool)
	for _, result := range report.Results {
		found[result.FullPath] = true
	}
	for _, dir := range []string{"upper", "lower", "union", "alias"} {
		if !found[filepath.Join(root, dir, "duplicate")] {
			t.Fatalf("missing distinct alias %q: %v", dir, found)
		}
	}
}
