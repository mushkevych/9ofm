package model

import (
	"strings"
	"testing"
)

func TestReadFileTreeRequiresNamespacePath(t *testing.T) {
	if _, err := ReadFileTree("#c"); err == nil || !strings.Contains(err.Error(), "under /") {
		t.Fatalf("expected a namespace path error, got %v", err)
	}
}
