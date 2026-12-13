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

func statUnionFixture(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func sharedPlan9UnionParents(t *testing.T) (left, right, leftLower, rightLower string) {
	t.Helper()
	root := t.TempDir()
	upper := filepath.Join(root, "upper")
	leftLower, rightLower = filepath.Join(root, "left-lower"), filepath.Join(root, "right-lower")
	left, right = filepath.Join(root, "left"), filepath.Join(root, "right")
	for _, dir := range []string{upper, leftLower, rightLower, left, right} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, union := range [][2]string{{left, leftLower}, {right, rightLower}} {
		mount, lower := union[0], union[1]
		if err := syscall.Bind(upper, mount, syscall.MREPL); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := syscall.Unmount("", mount); err != nil {
				t.Error(err)
			}
		})
		if err := syscall.Bind(lower, mount, syscall.MAFTER); err != nil {
			t.Fatal(err)
		}
	}
	if !os.SameFile(statUnionFixture(t, left), statUnionFixture(t, right)) {
		t.Fatal("union parents must report the same first layer")
	}
	return left, right, leftLower, rightLower
}

func TestMovePlan9UnionParentsWithSharedFirstLayer(t *testing.T) {
	left, right, leftLower, _ := sharedPlan9UnionParents(t)
	data := []byte("lower layer")
	if err := os.WriteFile(filepath.Join(leftLower, "source"), data, 0600); err != nil {
		t.Fatal(err)
	}
	source, target := filepath.Join(left, "source"), filepath.Join(right, "target")
	result, err := Move(context.Background(), Request{source, target, statUnionFixture(t, source)})
	if result.Changed || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("move between unions = %+v, %v", result, err)
	}
	assertMoveData(t, source, data)
	for _, name := range []string{target, filepath.Join(leftLower, "target")} {
		if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unexpected destination %q: %v", name, err)
		}
	}
}

func TestReplacePlan9UnionParentsWithSharedFirstLayer(t *testing.T) {
	left, right, leftLower, rightLower := sharedPlan9UnionParents(t)
	incoming, original := []byte("incoming"), []byte("original")
	backingSource, backingTarget := filepath.Join(leftLower, "source"), filepath.Join(rightLower, "target")
	for name, data := range map[string][]byte{backingSource: incoming, backingTarget: original} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	source, target := filepath.Join(left, "source"), filepath.Join(right, "target")
	fromInfo, toInfo := statUnionFixture(t, source), statUnionFixture(t, target)
	journal := filepath.Join(filepath.Dir(left), "recovery")
	result, err := Replace(context.Background(), ReplaceRequest{Request{source, target, fromInfo}, toInfo, journal})
	var opErr *OperationError
	if !errors.Is(err, errors.ErrUnsupported) || !errors.As(err, &opErr) || opErr.Phase != PhaseValidate ||
		result.Changed || result.Published || len(result.Retained) != 0 {
		t.Fatalf("replace between unions = %+v, %v", result, err)
	}
	assertMoveData(t, source, incoming)
	assertMoveData(t, target, original)
	if !os.SameFile(fromInfo, statUnionFixture(t, backingSource)) ||
		!os.SameFile(toInfo, statUnionFixture(t, backingTarget)) || !absent(journal) {
		t.Fatal("refusal changed file identities or created a journal")
	}
	for _, dir := range []string{left, right} {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("unexpected entries in %q: %v, %v", dir, entries, err)
		}
	}
}

func TestMovePlan9RefusesUnsupportedEntries(t *testing.T) {
	for _, name := range []string{"append-only", "control"} {
		t.Run(name, func(t *testing.T) {
			r := stagedFixture(t, []byte("ordinary"))
			path := filepath.Join(filepath.Dir(r.Source), name)
			var err error
			switch name {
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

func TestMoveTreeRefusesPlan9BindBoundary(t *testing.T) {
	r := treeFixture(t)
	branch := filepath.Join(r.Source, "empty")
	external := t.TempDir()
	marker := filepath.Join(external, "keep")
	if err := os.WriteFile(marker, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Bind(external, branch, syscall.MREPL|syscall.MCREATE); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Unmount("", branch); err != nil {
			t.Error(err)
		}
	})
	if result, err := Move(context.Background(), r); err == nil || result.Changed {
		t.Fatalf("move through bind = %+v, %v", result, err)
	}
	assertMoveData(t, marker, []byte("outside"))
	if !absent(r.Destination) {
		t.Fatal("unexpected destination")
	}
	assertNoMoveStage(t, r)
}

func TestMoveTreeNativePlan9(t *testing.T) {
	r := treeFixture(t)
	result, err := Move(context.Background(), r)
	if err != nil || !result.Published || len(result.Removed) == 0 || !absent(r.Source) {
		t.Fatalf("move = %+v, %v", result, err)
	}
	assertMoveData(t, filepath.Join(r.Destination, "deep/a/b/c/payload"), bytes.Repeat([]byte("tree data"), 6000))
}
