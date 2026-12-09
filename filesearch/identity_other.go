//go:build !plan9

package filesearch

import (
	"io/fs"
	"os"
)

func sameFile(a, b fs.FileInfo) bool {
	return os.SameFile(a, b)
}
