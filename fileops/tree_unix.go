//go:build darwin || linux

package fileops

import (
	"fmt"
	"os"
	"syscall"
)

func treeIdentity(info os.FileInfo) string {
	d := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", d.Dev, d.Ino)
}

func sameTreeDevice(a, b os.FileInfo) bool {
	return a.Sys().(*syscall.Stat_t).Dev == b.Sys().(*syscall.Stat_t).Dev
}
