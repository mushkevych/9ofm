package fileops

import (
	"os"
	"syscall"
)

func sameChangeIndicators(a, b os.FileInfo) bool {
	return a.Sys().(*syscall.Stat_t).Ctim == b.Sys().(*syscall.Stat_t).Ctim
}
