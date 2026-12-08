package model

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestReadFileTreeReportsMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := ReadFileTree(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected missing directory error, got %v", err)
	}
}
