package fileops

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRenamePlan9RefusesUnionCollision(t *testing.T) {
	upper, lower, union := t.TempDir(), t.TempDir(), t.TempDir()
	if err := syscall.Bind(upper, union, syscall.MREPL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", union); err != nil {
			t.Error(err)
		}
	})
	if err := syscall.Bind(lower, union, syscall.MAFTER); err != nil {
		t.Fatal(err)
	}
	for _, layers := range [][2]string{{upper, lower}, {lower, upper}} {
		original, occupied := filepath.Join(layers[0], "from"), filepath.Join(layers[1], "taken")
		for path, data := range map[string]string{original: "source bytes", occupied: "destination bytes"} {
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		from, to := filepath.Join(union, "from"), filepath.Join(union, "taken")
		before, err := os.Lstat(from)
		if err != nil {
			t.Fatal(err)
		}
		targetBefore, err := os.Lstat(to)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Rename(context.Background(), Request{from, to, before})
		if result.Changed || !errors.Is(err, fs.ErrExist) {
			t.Fatalf("rename %q over %q = %+v, %v", original, occupied, result, err)
		}
		if err := errors.Join(checkSource(from, before, os.Lstat), checkSource(to, targetBefore, os.Lstat)); err != nil {
			t.Fatal(err)
		}
		assertMoveData(t, from, []byte("source bytes"))
		assertMoveData(t, to, []byte("destination bytes"))
		if err := errors.Join(os.Remove(original), os.Remove(occupied)); err != nil {
			t.Fatal(err)
		}
	}
}
