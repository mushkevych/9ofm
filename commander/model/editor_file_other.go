//go:build !darwin && !linux && !plan9

package model

import (
	"fmt"
	"io/fs"
	"os"
	"runtime"
)

func openEditorFile(root fs.FS, path string, limit int64) (*EditorFile, []byte, error) {
	data, err := readTextFile(root, filesystemPath(path), limit, true)
	if err != nil {
		return nil, nil, err
	}
	return &EditorFile{
		path:        path,
		limit:       limit,
		unavailable: fmt.Errorf("%w on %s", ErrSaveUnsupported, runtime.GOOS),
	}, data, nil
}

func (f *EditorFile) save(_ []byte, _ func(*os.File, []byte) (int, error)) error {
	return f.unavailable
}
