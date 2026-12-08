package fileops

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func stagedFixture(t *testing.T, data []byte) Request {
	t.Helper()
	r := operationFixture(t)
	r.Destination = filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(r.Source, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(r.Source, 0640); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1600000000, 0)
	if err := os.Chtimes(r.Source, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	var err error
	r.ExpectedSource, err = os.Lstat(r.Source)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func stagedPrimitives(r Request) movePrimitives {
	return movePrimitives{
		rename: func(from, to string) error {
			if from == r.Source {
				return errNativeRelocation
			}
			return renameNoReplace(from, to)
		},
		transfer: io.Copy,
		metadata: preserveMoveMetadata,
		remove:   os.Remove,
	}
}

func TestStagedMovePreservesDataAndMetadata(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"multi-buffer", bytes.Repeat([]byte("abc\x00def"), 40000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := stagedFixture(t, tc.data)
			result, err := moveWith(context.Background(), r, stagedPrimitives(r))
			if err != nil || !result.Changed || !result.Published {
				t.Fatalf("move = %+v, %v", result, err)
			}
			assertMoveDestination(t, r, tc.data)
			if _, err := os.Lstat(r.Source); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("source remains: %v", err)
			}
			assertNoMoveStage(t, r)
		})
	}
}

func TestStagedMoveFailuresPreserveFiles(t *testing.T) {
	fault := errors.New("injected failure")
	for _, scenario := range []string{
		"native permission", "native unsupported", "stage creation", "partial transfer", "close",
		"wrong contents", "metadata", "source changed", "late collision", "publish error",
		"publish applied but errored", "published entry replaced", "ambiguous publication",
		"stage cleanup blocked", "source replacement after publish", "remove",
		"cancel during transfer", "cancel after publish", "cancel after remove",
	} {
		t.Run(scenario, func(t *testing.T) {
			r := stagedFixture(t, []byte("original"))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ops := stagedPrimitives(r)
			native := ops.rename
			var wantDest, wantStage string
			wantSource := "original"
			var wantPublished, wantComplete bool
			var wantPhase Phase
			var wantErr error
			switch scenario {
			case "native permission", "native unsupported":
				wantErr = fs.ErrPermission
				if scenario == "native unsupported" {
					wantErr = errors.ErrUnsupported
				}
				wantPhase = PhaseRename
				ops.rename = func(string, string) error { return wantErr }
			case "stage creation":
				wantPhase = PhaseStage
				ops.rename = func(from, to string) error {
					if err := os.Remove(filepath.Dir(to)); err != nil {
						t.Fatal(err)
					}
					return native(from, to)
				}
			case "partial transfer", "close", "wrong contents", "cancel during transfer":
				wantPhase = PhaseCopy
				ops.transfer = func(dst io.Writer, src io.Reader) (int64, error) {
					n, err := io.CopyN(dst, src, 1)
					if err != nil {
						return n, err
					}
					switch scenario {
					case "partial transfer":
						return n, fault
					case "close":
						return n, dst.(*os.File).Close()
					case "wrong contents":
						rest, err := io.ReadAll(src)
						if err != nil {
							return n, err
						}
						rest[0] ^= 1
						m, err := dst.Write(rest)
						return n + int64(m), err
					default:
						cancel()
						m, err := io.Copy(dst, src)
						return n + m, err
					}
				}
				if scenario == "wrong contents" {
					wantPhase = PhaseVerify
				}
				if scenario == "cancel during transfer" {
					wantErr = context.Canceled
				}
			case "metadata":
				wantPhase, wantErr = PhaseVerify, fault
				ops.metadata = func(string, os.FileInfo) error { return fault }
			case "source changed":
				wantSource, wantPhase = "modified", PhaseVerify
				ops.transfer = func(dst io.Writer, src io.Reader) (int64, error) {
					n, err := io.Copy(dst, src)
					if writeErr := os.WriteFile(r.Source, []byte(wantSource), 0640); writeErr != nil {
						t.Fatal(writeErr)
					}
					if timeErr := os.Chtimes(r.Source, time.Time{}, r.ExpectedSource.ModTime().Add(time.Minute)); timeErr != nil {
						t.Fatal(timeErr)
					}
					return n, err
				}
			case "late collision", "publish error", "publish applied but errored", "published entry replaced", "ambiguous publication", "stage cleanup blocked", "source replacement after publish", "cancel after publish":
				ops.rename = func(from, to string) error {
					if from == r.Source {
						return native(from, to)
					}
					switch scenario {
					case "late collision":
						wantDest, wantPhase, wantErr = "late", PhasePublish, fs.ErrExist
						if err := os.WriteFile(to, []byte(wantDest), 0600); err != nil {
							t.Fatal(err)
						}
						return native(from, to)
					case "publish error":
						wantPhase, wantErr = PhasePublish, fault
						return fault
					case "stage cleanup blocked":
						wantStage, wantPhase, wantErr = from, PhasePublish, fault
						if err := native(from, from+"-displaced"); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(from, []byte("foreign stage"), 0600); err != nil {
							t.Fatal(err)
						}
						return fault
					}
					if err := native(from, to); err != nil {
						return err
					}
					wantPublished, wantDest = true, "original"
					switch scenario {
					case "publish applied but errored":
						wantPhase, wantErr = PhasePublish, fault
						return fault
					case "published entry replaced", "ambiguous publication":
						wantDest, wantPhase = "foreign", PhaseVerify
						if err := native(to, to+"-displaced"); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(to, []byte(wantDest), 0600); err != nil {
							t.Fatal(err)
						}
						if scenario == "ambiguous publication" {
							wantPublished, wantStage, wantPhase, wantErr = false, from, PhasePublish, fault
							return fault
						}
					case "source replacement after publish":
						wantPhase, wantSource = PhaseRemove, "replacement"
						if err := renameNoReplace(r.Source, r.Source+"-displaced"); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(r.Source, []byte(wantSource), 0600); err != nil {
							t.Fatal(err)
						}
					default:
						wantPhase, wantErr = PhaseRemove, context.Canceled
						cancel()
					}
					return nil
				}
			case "remove":
				wantPublished, wantDest, wantPhase, wantErr = true, "original", PhaseRemove, fault
				ops.remove = func(string) error { return fault }
			case "cancel after remove":
				wantComplete, wantPublished, wantDest = true, true, "original"
				ops.remove = func(path string) error {
					err := os.Remove(path)
					cancel()
					return err
				}
			}
			result, err := moveWith(ctx, r, ops)
			if wantComplete {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(r.Source); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("source after completed move: %v", err)
				}
			} else {
				var opErr *OperationError
				if !errors.As(err, &opErr) || opErr.Phase != wantPhase || (wantErr != nil && !errors.Is(err, wantErr)) {
					t.Fatalf("move error = %v, want phase %s and cause %v", err, wantPhase, wantErr)
				}
				assertMoveData(t, r.Source, []byte(wantSource))
			}
			if result.Published != wantPublished || result.Changed != wantPublished {
				t.Fatalf("move result = %+v, want published %v", result, wantPublished)
			}
			if wantDest == "" {
				if _, err := os.Lstat(r.Destination); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("destination after move: %v", err)
				}
			} else {
				assertMoveData(t, r.Destination, []byte(wantDest))
			}
			if wantStage != "" {
				if len(result.Retained) != 2 || result.Retained[0] != wantStage || result.Retained[1] != r.Destination {
					t.Fatalf("retained = %v, want %s and %s", result.Retained, wantStage, r.Destination)
				}
				if scenario == "stage cleanup blocked" {
					assertMoveData(t, wantStage, []byte("foreign stage"))
					assertMoveData(t, wantStage+"-displaced", []byte("original"))
				}
			} else if len(result.Retained) != 0 {
				t.Fatalf("unexpected retained artifacts: %v", result.Retained)
			} else {
				assertNoMoveStage(t, r)
			}
		})
	}
}

func TestMoveNativeDirectoryAndNoOp(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(source)
	if err != nil {
		t.Fatal(err)
	}
	r := Request{source, root + "/./source", info}
	if result, err := Move(context.Background(), r); err != nil || result.Changed {
		t.Fatalf("unchanged move = %+v, %v", result, err)
	}
	r.Destination = filepath.Join(root, "target")
	if result, err := Move(context.Background(), r); err != nil || !result.Changed || result.Published {
		t.Fatalf("directory move = %+v, %v", result, err)
	}
	after, err := os.Lstat(r.Destination)
	if err != nil || !os.SameFile(info, after) {
		t.Fatalf("directory was not renamed natively: %v", err)
	}
}

func assertMoveDestination(t *testing.T, r Request, data []byte) {
	t.Helper()
	assertMoveData(t, r.Destination, data)
	info, err := os.Lstat(r.Destination)
	if err != nil {
		t.Fatal(err)
	}
	if !sameMoveMetadata(r.ExpectedSource, info) {
		t.Fatalf("destination metadata = %s %d %s, source = %s %d %s", info.Mode(), info.Size(), info.ModTime(),
			r.ExpectedSource.Mode(), r.ExpectedSource.Size(), r.ExpectedSource.ModTime())
	}
}

func assertMoveData(t *testing.T, path string, data []byte) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("%s = %d bytes, %v, want %d bytes with matching contents", path, len(got), err, len(data))
	}
}

func assertNoMoveStage(t *testing.T, r Request) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(r.Destination))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".9ofm-move-") {
			t.Fatalf("staging entry remains: %s", entry.Name())
		}
	}
}

func TestMoveProgressCancellationAtPhaseBoundary(t *testing.T) {
	for _, phase := range []Phase{PhaseCopy, PhaseVerify, PhasePublish, PhaseRemove} {
		t.Run(string(phase), func(t *testing.T) {
			r := stagedFixture(t, []byte("original"))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx = WithProgress(ctx, func(p Progress) {
				if p.Phase == phase {
					cancel()
				}
			})
			result, err := moveWith(ctx, r, stagedPrimitives(r))
			if !errors.Is(err, context.Canceled) || result.Published != (phase == PhaseRemove) {
				t.Fatalf("move = %+v, %v", result, err)
			}
			assertMoveData(t, r.Source, []byte("original"))
			if result.Published {
				assertMoveData(t, r.Destination, []byte("original"))
			} else if !absent(r.Destination) {
				t.Fatal("destination exists before publication")
			}
			assertNoMoveStage(t, r)
		})
	}
}
