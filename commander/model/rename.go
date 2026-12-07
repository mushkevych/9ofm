package model

import "path/filepath"

// RenamePath moves an entry without replacing an existing destination.
func RenamePath(source, destination string) error {
	source, destination = filepath.Clean(source), filepath.Clean(destination)
	if source == destination {
		return nil
	}
	return renameNoReplace(source, destination)
}
