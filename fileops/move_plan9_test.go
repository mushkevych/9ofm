package fileops

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMoveAcrossPlan9Mount(t *testing.T) {
	data := bytes.Repeat([]byte("across a mount\x00"), 24000)
	r := stagedFixture(t, data)
	mountpoint := filepath.Dir(r.Destination)
	cmd := exec.Command("/bin/ramfs", "-m", mountpoint)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("mount disposable ramfs: %v", err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", mountpoint); err != nil {
			t.Error(err)
		}
	})
	left, err := os.Stat(filepath.Dir(r.Source))
	if err != nil {
		t.Fatal(err)
	}
	right, err := os.Stat(mountpoint)
	if err != nil {
		t.Fatal(err)
	}
	if left.Sys().(*syscall.Dir).Dev == right.Sys().(*syscall.Dir).Dev {
		t.Fatal("ramfs did not create a distinct mount")
	}
	for range 2 {
		result, err := Move(context.Background(), r)
		if err != nil || !result.Published {
			t.Fatalf("move across ramfs = %+v, %v", result, err)
		}
		assertMoveDestination(t, r, data)
		if _, err := os.Lstat(r.Source); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("source after move: %v", err)
		}
		assertNoMoveStage(t, r)
		r.Source, r.Destination = r.Destination, r.Source
		r.ExpectedSource, err = os.Lstat(r.Source)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestMovePlan9BindAlias(t *testing.T) {
	r := stagedFixture(t, []byte("bound"))
	alias := filepath.Dir(r.Destination)
	if err := syscall.Bind(filepath.Dir(r.Source), alias, syscall.MREPL|syscall.MCREATE); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", alias); err != nil {
			t.Error(err)
		}
	})
	r.Destination = filepath.Join(alias, filepath.Base(r.Source))
	if result, err := Move(context.Background(), r); err != nil || result.Changed {
		t.Fatalf("move onto bound alias = %+v, %v", result, err)
	}
	assertMoveData(t, r.Source, []byte("bound"))
	assertMoveData(t, r.Destination, []byte("bound"))
}

func TestMovePlan9RefusesUnsupportedEntries(t *testing.T) {
	for _, name := range []string{"directory", "append-only", "control"} {
		t.Run(name, func(t *testing.T) {
			r := stagedFixture(t, []byte("ordinary"))
			path := filepath.Join(filepath.Dir(r.Source), name)
			var err error
			switch name {
			case "directory":
				err = os.Mkdir(path, 0700)
			case "append-only":
				err = os.WriteFile(path, []byte("append"), os.ModeAppend|0600)
			case "control":
				path = filepath.Join(filepath.Dir(r.Source), "ctl")
				err = os.WriteFile(path, []byte("control"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			r.Source = path
			r.ExpectedSource, err = os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Move(context.Background(), r)
			if result.Changed || !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("move unsupported entry = %+v, %v", result, err)
			}
			if err := checkSource(path, r.ExpectedSource, os.Lstat); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(r.Destination); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("destination after refused move: %v", err)
			}
			assertNoMoveStage(t, r)
		})
	}
}
