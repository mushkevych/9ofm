//go:build !plan9

package fileops

import (
	"errors"
	"fmt"
	"os"
)

func eligibleMoveSource(path string, file, _ os.FileInfo) error {
	if file.Mode()&^os.ModePerm != 0 {
		return fmt.Errorf("cross-directory move requires an ordinary regular file at %q: %w", path, errors.ErrUnsupported)
	}
	return nil
}

func eligibleMoveParent(string, os.FileInfo) error { return nil }

func checkReplaceBoundary(string) error { return nil }
