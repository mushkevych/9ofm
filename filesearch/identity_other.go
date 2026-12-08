//go:build !plan9

package filesearch

import (
	"io/fs"
	"os"
)

func sameDirectory(a, b fs.FileInfo) bool {
	return os.SameFile(a, b)
}
