//go:build !plan9

package model

import "os"

func makeCopyDirectory(path string) (os.FileInfo, error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	return os.Lstat(path)
}
