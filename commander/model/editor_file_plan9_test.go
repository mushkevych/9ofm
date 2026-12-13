package model

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func plan9EditorFixture(t *testing.T) (*EditorFile, string, string) {
	t.Helper()
	journal := filepath.Join(t.TempDir(), "recovery")
	t.Setenv("9OFM_RECOVERY_DIR", journal)
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, []byte("original"), 0o640); err != nil {
		t.Fatal(err)
	}
	file, data, err := NewLocalFilesystemSession().OpenEditorFile(path, 64)
	if err != nil || string(data) != "original" {
		t.Fatalf("open: %q, %v", data, err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := file.SaveUnavailable(); err != nil {
		t.Fatal(err)
	}
	return file, path, journal
}

func checkPlan9EditorDisk(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("disk bytes = %q, %v; want %q", got, err, want)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("unexpected staging or backup entries: %v, %v", entries, err)
	}
}

func TestEditorFilePlan9SaveRepeatedly(t *testing.T) {
	file, path, journal := plan9EditorFixture(t)
	original := file.baseline.info
	for _, contents := range []string{"replacement", "", "世界\r\n"} {
		if err := file.Save([]byte(contents)); err != nil {
			t.Fatal(err)
		}
		checkPlan9EditorDisk(t, path, contents)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(original, info) || !samePlan9SaveMetadata(original, info) {
			t.Fatal("save did not replace the file and preserve mode, owner, and group")
		}
		entries, err := os.ReadDir(journal)
		if err != nil || len(entries) != 0 {
			t.Fatalf("unexpected recovery records: %v, %v", entries, err)
		}
	}
}

func TestEditorFilePlan9Conflict(t *testing.T) {
	for _, changeDuringStage := range []bool{false, true} {
		file, path, _ := plan9EditorFixture(t)
		change := func() {
			t.Helper()
			if err := os.WriteFile(path, []byte("external"), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		if !changeDuringStage {
			change()
		}
		err := file.save([]byte("edited"), func(f *os.File, data []byte) (int, error) {
			if changeDuringStage {
				change()
			}
			return f.Write(data)
		})
		if !errors.Is(err, ErrSaveConflict) {
			t.Fatalf("save = %v; want conflict", err)
		}
		checkPlan9EditorDisk(t, path, "external")
	}
}

func TestEditorFilePlan9StageAndJournalFailures(t *testing.T) {
	file, path, journal := plan9EditorFixture(t)
	if err := file.save([]byte("edited"), func(f *os.File, data []byte) (int, error) {
		return f.Write(data[:1])
	}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write = %v", err)
	}
	checkPlan9EditorDisk(t, path, "original")

	t.Setenv("9OFM_RECOVERY_DIR", "relative")
	if err := file.Save([]byte("edited")); err == nil {
		t.Fatal("save succeeded with an invalid recovery directory")
	}
	checkPlan9EditorDisk(t, path, "original")

	t.Setenv("9OFM_RECOVERY_DIR", journal)
	if err := file.Save([]byte("edited")); err != nil {
		t.Fatalf("retry: %v", err)
	}
	checkPlan9EditorDisk(t, path, "edited")
}

func TestEditorFilePlan9RefusesBoundFile(t *testing.T) {
	_, path, _ := plan9EditorFixture(t)
	dir := t.TempDir()
	cmd := exec.Command("/bin/ramfs", "-m", dir)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("mount ramfs: %v", err)
	}
	defer syscall.Unmount("", dir)
	bound := filepath.Join(dir, "bound")
	if err := os.WriteFile(bound, []byte("bound"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Bind(bound, path, syscall.MREPL); err != nil {
		t.Fatal(err)
	}
	defer syscall.Unmount("", path)

	file, data, err := NewLocalFilesystemSession().OpenEditorFile(path, 64)
	if err != nil || string(data) != "bound" {
		t.Fatalf("open bound file: %q, %v", data, err)
	}
	defer file.Close()
	if err := file.SaveUnavailable(); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("save availability for bound file: %v", err)
	}
}

func TestEditorFilePlan9RefusesSameMountBoundFile(t *testing.T) {
	dir := t.TempDir()
	path, bound := filepath.Join(dir, "source file"), filepath.Join(dir, "bound file")
	for _, name := range []string{path, bound} {
		if err := os.WriteFile(name, []byte(filepath.Base(name)), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Bind(bound, path, syscall.MREPL); err != nil {
		t.Fatal(err)
	}
	defer syscall.Unmount("", path)

	file, data, err := NewLocalFilesystemSession().OpenEditorFile(path, 64)
	if err != nil || string(data) != "bound file" {
		t.Fatalf("open bound file: %q, %v", data, err)
	}
	defer file.Close()
	if err := file.SaveUnavailable(); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("save availability for bound file: %v", err)
	}
}

func TestEditorFilePlan9RefusesFileBoundDuringSave(t *testing.T) {
	file, path, journal := plan9EditorFixture(t)
	err := file.save([]byte("edited"), func(f *os.File, data []byte) (int, error) {
		// Keep the same QID and contents so only the mount-table check can
		// detect the new boundary before the backup rename.
		if err := syscall.Bind(path, path, syscall.MREPL); err != nil {
			return 0, err
		}
		t.Cleanup(func() {
			if err := syscall.Unmount("", path); err != nil {
				t.Error(err)
			}
		})
		return f.Write(data)
	})
	if !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("save = %v; want unsupported", err)
	}
	checkPlan9EditorDisk(t, path, "original")
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recovery directory should not have been created: %v", err)
	}
}
