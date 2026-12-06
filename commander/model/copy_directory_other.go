//go:build !plan9

package model

import "os"

func makeCopyDirectory(path string) error {
	return os.Mkdir(path, 0700)
}
