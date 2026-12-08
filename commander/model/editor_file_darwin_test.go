package model

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEditorFileRefusesDarwinACL(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(name, []byte("original"), 0o640); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("/bin/chmod", "+a", "everyone allow read", name).CombinedOutput()
	if err != nil {
		t.Fatalf("set test ACL: %v (%s)", err, output)
	}
	file, _, err := NewLocalFilesystemSession().OpenEditorFile(name, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Save([]byte("edited")); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("expected save to refuse an ACL, got %v", err)
	}
	assertSavedBytes(t, name, "original")
}
