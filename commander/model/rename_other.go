//go:build !plan9 && !darwin && !linux

package model

import (
	"errors"
	"fmt"
)

func renameNoReplace(source, destination string) error {
	return fmt.Errorf("rename %q to %q without replacement: %w", source, destination, errors.ErrUnsupported)
}
