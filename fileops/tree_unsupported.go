//go:build !linux && !darwin && !plan9

package fileops

import "os"

func treeIdentity(os.FileInfo) string              { return "" }
func sameTreeDevice(os.FileInfo, os.FileInfo) bool { return false }
