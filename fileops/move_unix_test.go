//go:build darwin || linux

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

func TestMoveFallsBackOnNativeCrossDeviceError(t *testing.T) {
	r := stagedFixture(t, []byte("cross-device"))
	ops := stagedPrimitives(r)
	ops.rename = func(from, to string) error {
		if from == r.Source {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
		}
		return renameNoReplace(from, to)
	}
	result, err := moveWith(context.Background(), r, ops)
	if err != nil || !result.Published {
		t.Fatalf("move after EXDEV = %+v, %v", result, err)
	}
	assertMoveDestination(t, r, []byte("cross-device"))
	if _, err := os.Lstat(r.Source); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("source after move: %v", err)
	}
}

func TestMoveTreatsDistinctHardLinksAsCollision(t *testing.T) {
	r := operationFixture(t)
	if err := os.Link(r.Source, r.Destination); err != nil {
		t.Fatal(err)
	}
	result, err := Move(context.Background(), r)
	if result.Changed || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("move onto distinct hard link = %+v, %v", result, err)
	}
	for _, path := range []string{r.Source, r.Destination} {
		if err := checkSource(path, r.ExpectedSource, os.Lstat); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMoveOntoSameEntryByCaseAlias(t *testing.T) {
	r := operationFixture(t)
	r.Destination = filepath.Join(filepath.Dir(r.Source), "SOURCE")
	if _, err := os.Lstat(r.Destination); errors.Is(err, fs.ErrNotExist) {
		t.Skip("fixture filesystem uses case-sensitive names")
	} else if err != nil {
		t.Fatal(err)
	}
	result, err := Move(context.Background(), r)
	if err != nil || result.Changed {
		t.Fatalf("move onto case alias = %+v, %v", result, err)
	}
	if err := checkSource(r.Source, r.ExpectedSource, os.Lstat); err != nil {
		t.Fatal(err)
	}
}
