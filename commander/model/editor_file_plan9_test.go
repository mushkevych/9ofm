package model

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEditorFilePlan9RefusesReplacement(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(name, []byte("original"), 0o640); err != nil {
		t.Fatal(err)
	}
	file, data, err := NewLocalFilesystemSession().OpenEditorFile(name, 64)
	if err != nil || string(data) != "original" {
		t.Fatalf("open: %q, %v", data, err)
	}
	defer file.Close()
	if !errors.Is(file.SaveUnavailable(), ErrSaveUnsupported) {
		t.Fatalf("save availability: %v", file.SaveUnavailable())
	}
	if err := file.Save([]byte("replacement")); !errors.Is(err, ErrSaveUnsupported) {
		t.Fatalf("expected safe refusal, got %v", err)
	}
	original, err := os.ReadFile(name)
	if err != nil || string(original) != "original" {
		t.Fatalf("source changed to %q, %v", original, err)
	}
}
