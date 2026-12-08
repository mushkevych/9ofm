//go:build !plan9

package fileops

import "os"

func makeCopyDirectory(path string) (os.FileInfo, bool, error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, false, err
	}
	info, err := os.Lstat(path)
	return info, true, err
}
