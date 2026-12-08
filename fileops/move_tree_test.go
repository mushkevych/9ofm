package fileops

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func treeFixture(t *testing.T) Request {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source")
	for _, name := range []string{"empty", "deep/a/b/c"} {
		if err := os.MkdirAll(filepath.Join(source, name), 0750); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a", "deep/a/b/c/payload"} {
		if err := os.WriteFile(filepath.Join(source, name), bytes.Repeat([]byte("tree data"), 6000), 0640); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(source)
	if err != nil {
		t.Fatal(err)
	}
	return Request{source, filepath.Join(t.TempDir(), "target"), info}
}

func TestStagedTreeMove(t *testing.T) {
	for _, name := range []string{"complete", "partial source deletion", "late collision", "partial copy", "source change", "empty", "self"} {
		t.Run(name, func(t *testing.T) {
			r := treeFixture(t)
			ops := stagedPrimitives(r)
			native := ops.rename
			injected := errors.New("injected failure")
			var payload = bytes.Repeat([]byte("tree data"), 6000)
			switch name {
			case "partial source deletion":
				ops.remove = func(path string) error {
					if filepath.Base(path) == "a" && filepath.Dir(path) == r.Source {
						return injected
					}
					return os.Remove(path)
				}
			case "late collision":
				ops.rename = func(from, to string) error {
					if to == r.Destination && from != r.Source {
						if err := os.Mkdir(to, 0700); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(to, "foreign"), []byte("keep"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					return native(from, to)
				}
			case "partial copy":
				ops.transfer = func(w io.Writer, from io.Reader) (int64, error) {
					n, err := io.CopyN(w, from, 10)
					return n, errors.Join(err, injected)
				}
			case "source change":
				ops.transfer = func(w io.Writer, from io.Reader) (int64, error) {
					n, err := io.Copy(w, from)
					return n, errors.Join(err, os.WriteFile(filepath.Join(r.Source, "new"), []byte("new"), 0600))
				}
			case "empty":
				r.Source = filepath.Join(r.Source, "empty")
				info, err := os.Lstat(r.Source)
				if err != nil {
					t.Fatal(err)
				}
				r.ExpectedSource = info
				ops = stagedPrimitives(r)
			case "self":
				r.Destination = filepath.Join(r.Source, "deep", "target")
			}
			result, err := moveWith(context.Background(), r, ops)
			switch name {
			case "complete", "empty":
				if err != nil || !result.Published || !absent(r.Source) || len(result.Removed) == 0 {
					t.Fatalf("move = %+v, %v", result, err)
				}
				if name == "empty" {
					entries, err := os.ReadDir(r.Destination)
					if err != nil || len(entries) != 0 {
						t.Fatalf("destination = %v, %v", entries, err)
					}
				} else {
					assertMoveData(t, filepath.Join(r.Destination, "deep/a/b/c/payload"), payload)
				}
			case "partial source deletion":
				if !errors.Is(err, injected) || !result.Published || len(result.Removed) == 0 {
					t.Fatalf("partial move = %+v, %v", result, err)
				}
				assertMoveData(t, filepath.Join(r.Source, "a"), payload)
				assertMoveData(t, filepath.Join(r.Destination, "deep/a/b/c/payload"), payload)
			default:
				if err == nil || result.Published || len(result.Removed) != 0 {
					t.Fatalf("move = %+v, %v", result, err)
				}
				assertMoveData(t, filepath.Join(r.Source, "a"), payload)
				if name == "late collision" {
					assertMoveData(t, filepath.Join(r.Destination, "foreign"), []byte("keep"))
				} else if _, err := os.Lstat(r.Destination); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("destination after refused move: %v", err)
				}
			}
			assertNoMoveStage(t, r)
		})
	}
}
