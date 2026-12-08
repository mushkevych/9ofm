package fileops

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func operationFixture(t *testing.T) Request {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.WriteFile(source, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(source)
	if err != nil {
		t.Fatal(err)
	}
	return Request{source, filepath.Join(root, "target"), info}
}

func assertOriginalIntact(t *testing.T, r Request) {
	t.Helper()
	if data, err := os.ReadFile(r.Source); err != nil || string(data) != "original" {
		t.Fatalf("source = %q, %v", data, err)
	}
	if _, err := os.Lstat(r.Destination); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("destination remains: %v", err)
	}
}

func TestRenameFailurePreservesNativeError(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind ErrorKind
	}{
		{fs.ErrExist, Collision},
		{fs.ErrPermission, Permission},
		{errors.ErrUnsupported, Unsupported},
		{fs.ErrInvalid, Other},
	} {
		r := operationFixture(t)
		nativeErr := &os.LinkError{Op: "rename", Old: r.Source, New: r.Destination, Err: tc.err}
		result, err := rename(context.Background(), r, func(string, string) error { return nativeErr })
		var opErr *OperationError
		var linkErr *os.LinkError
		if result.Changed || !errors.Is(err, tc.err) || !errors.As(err, &linkErr) ||
			!errors.As(err, &opErr) || opErr.Kind != tc.kind || opErr.Phase != PhaseRename ||
			opErr.Source != r.Source || opErr.Destination != r.Destination {
			t.Fatalf("rename = %+v, %+v", result, opErr)
		}
		assertOriginalIntact(t, r)
	}
}

func TestRenameSkipsNativeMutationForStaleSource(t *testing.T) {
	r := operationFixture(t)
	displaced := filepath.Join(filepath.Dir(r.Source), "displaced")
	if err := os.Rename(r.Source, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.Source, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := rename(context.Background(), r, func(string, string) error {
		t.Fatal("rename called for replaced source")
		return nil
	})
	var opErr *OperationError
	if result.Changed || !errors.As(err, &opErr) || opErr.Phase != PhaseValidate {
		t.Fatalf("rename = %+v, %v", result, err)
	}
	assertOriginalIntact(t, r)
}

func TestCopyCanceledAfterPartialTransfer(t *testing.T) {
	r := operationFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result, err := copyWith(ctx, r, func(to io.Writer, from io.Reader) (int64, error) {
		n, err := io.CopyN(to, from, 1)
		if err != nil {
			return n, err
		}
		cancel()
		m, err := io.Copy(to, from)
		return n + m, err
	})
	var opErr *OperationError
	if result.Changed || len(result.Retained) != 0 || !errors.Is(err, context.Canceled) ||
		!errors.As(err, &opErr) || opErr.Phase != PhaseCopy {
		t.Fatalf("copy = %+v, %v", result, err)
	}
	assertOriginalIntact(t, r)
}
