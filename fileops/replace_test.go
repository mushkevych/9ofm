package fileops

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func replacementFixture(t *testing.T, crossDirectory bool) ReplaceRequest {
	t.Helper()
	r := stagedFixture(t, []byte("incoming"))
	if !crossDirectory {
		r.Destination = filepath.Join(filepath.Dir(r.Source), "target")
	}
	if err := os.WriteFile(r.Destination, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(r.Destination)
	if err != nil {
		t.Fatal(err)
	}
	return ReplaceRequest{r, info, filepath.Join(t.TempDir(), "recovery")}
}

func TestReplaceNativeAndStaged(t *testing.T) {
	for _, cross := range []bool{false, true} {
		r := replacementFixture(t, cross)
		result, err := Replace(context.Background(), r)
		if err != nil || !result.Published || len(result.Retained) != 0 {
			t.Fatalf("replace = %+v, %v", result, err)
		}
		assertMoveData(t, r.Destination, []byte("incoming"))
		if !absent(r.Source) {
			t.Fatal("source remains")
		}
		entries, err := os.ReadDir(r.JournalDirectory)
		if err != nil || len(entries) != 0 {
			t.Fatalf("journal directory: %v, %v", entries, err)
		}
	}
}

func TestReplaceFaultsRetainRecoveryData(t *testing.T) {
	failure := errors.New("injected failure")
	for _, name := range []string{"before backup", "after backup", "before publish", "after publish", "unverified publish", "foreign entry", "remove source", "remove backup"} {
		t.Run(name, func(t *testing.T) {
			r := replacementFixture(t, true)
			ops := movePrimitives{renameNoReplace, io.Copy, preserveMoveMetadata, os.Remove}
			var backup string
			ops.rename = func(from, to string) error {
				if from == r.Destination && strings.HasPrefix(filepath.Base(to), ".9ofm-backup-") {
					backup = to
					if name == "before backup" {
						return failure
					}
					if name == "after backup" {
						return errors.Join(renameNoReplace(from, to), failure)
					}
				}
				if strings.HasPrefix(filepath.Base(from), ".9ofm-move-") {
					switch name {
					case "before publish":
						return failure
					case "after publish":
						return errors.Join(renameNoReplace(from, to), failure)
					case "unverified publish":
						return renameNoReplace(from, to+"-elsewhere")
					case "foreign entry":
						return errors.Join(os.WriteFile(to, []byte("foreign"), 0600), fs.ErrExist)
					}
				}
				return renameNoReplace(from, to)
			}
			ops.remove = func(path string) error {
				if (name == "remove source" && path == r.Source) || (name == "remove backup" && path == backup) {
					return failure
				}
				return os.Remove(path)
			}
			result, err := replaceWith(context.Background(), r, ops)
			if err == nil {
				t.Fatal("expected replacement failure")
			}
			switch name {
			case "before backup", "before publish":
				assertMoveData(t, r.Source, []byte("incoming"))
				assertMoveData(t, r.Destination, []byte("original"))
				if !absent(backup) || len(result.Retained) != 0 {
					t.Fatalf("unexpected recovery artifacts: %+v", result)
				}
			default:
				assertMoveData(t, backup, []byte("original"))
				if len(result.Retained) == 0 {
					t.Fatal("missing recovery record")
				}
				record, err := os.ReadFile(result.Retained[0])
				if err != nil || !strings.Contains(string(record), backup) || !strings.Contains(string(record), r.Source) {
					t.Fatalf("recovery record = %q, %v", record, err)
				}
				switch name {
				case "after backup":
					if !absent(r.Destination) {
						t.Fatal("destination still exists after backup")
					}
				case "foreign entry":
					assertMoveData(t, r.Destination, []byte("foreign"))
				case "unverified publish":
					if result.Published || !result.Changed || !absent(r.Destination) || strings.Contains(string(record), `"phase":"published"`) {
						t.Fatalf("unverified publication was marked complete: %+v, record %s", result, record)
					}
					assertMoveData(t, r.Destination+"-elsewhere", []byte("incoming"))
				default:
					assertMoveData(t, r.Destination, []byte("incoming"))
				}
				if name != "remove backup" {
					assertMoveData(t, r.Source, []byte("incoming"))
				} else if !absent(r.Source) {
					t.Fatal("source remains after successful replacement")
				}
			}
		})
	}
}

func TestReplaceRefusesChangedConfirmation(t *testing.T) {
	r := replacementFixture(t, false)
	if err := os.WriteFile(r.Destination, []byte("changed length"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Replace(context.Background(), r); err == nil {
		t.Fatal("accepted a changed destination")
	}
	assertMoveData(t, r.Source, []byte("incoming"))
	assertMoveData(t, r.Destination, []byte("changed length"))
}

func TestReplaceRetriesBackupNameCollision(t *testing.T) {
	r := replacementFixture(t, false)
	ops := movePrimitives{renameNoReplace, io.Copy, preserveMoveMetadata, os.Remove}
	var collision string
	ops.rename = func(from, to string) error {
		if from == r.Destination && collision == "" {
			collision = to
			if err := os.WriteFile(to, []byte("foreign"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return renameNoReplace(from, to)
	}
	if result, err := replaceWith(context.Background(), r, ops); err != nil || !result.Published {
		t.Fatalf("replace after backup collision = %+v, %v", result, err)
	}
	assertMoveData(t, collision, []byte("foreign"))
	assertMoveData(t, r.Destination, []byte("incoming"))
}

func TestReplaceStopsWhenJournalCannotBeCreated(t *testing.T) {
	r := replacementFixture(t, true)
	if err := os.WriteFile(r.JournalDirectory, []byte("occupied recovery path"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Replace(context.Background(), r)
	if err == nil || result.Changed || result.Published {
		t.Fatalf("replace without journal = %+v, %v", result, err)
	}
	assertMoveData(t, r.Source, []byte("incoming"))
	assertMoveData(t, r.Destination, []byte("original"))
	assertNoMoveStage(t, r.Request)
}

func TestReplaceSiblingRestoresAfterPublishFailure(t *testing.T) {
	r := replacementFixture(t, false)
	failure := errors.New("injected publication failure")
	ops := movePrimitives{renameNoReplace, io.Copy, preserveMoveMetadata, os.Remove}
	ops.rename = func(from, to string) error {
		if from == r.Source {
			return failure
		}
		return renameNoReplace(from, to)
	}
	result, err := replaceWith(context.Background(), r, ops)
	if !errors.Is(err, failure) || result.Published || len(result.Retained) != 0 {
		t.Fatalf("replace = %+v, %v", result, err)
	}
	assertMoveData(t, r.Source, []byte("incoming"))
	assertMoveData(t, r.Destination, []byte("original"))
	for _, dir := range []string{filepath.Dir(r.Source), r.JournalDirectory} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.Name() != filepath.Base(r.Source) && entry.Name() != filepath.Base(r.Destination) {
				t.Fatalf("unexpected recovery artifact %s in %s", entry.Name(), dir)
			}
		}
	}
}
