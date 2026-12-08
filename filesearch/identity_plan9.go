package filesearch

import (
	"io/fs"
	"syscall"
)

func sameDirectory(a, b fs.FileInfo) bool {
	left, ok := a.Sys().(*syscall.Dir)
	right, rightOK := b.Sys().(*syscall.Dir)
	return ok && rightOK && left.Type == right.Type && left.Dev == right.Dev &&
		left.Qid.Path == right.Qid.Path
}
