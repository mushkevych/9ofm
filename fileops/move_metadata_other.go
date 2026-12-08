//go:build !plan9 && !linux && !darwin

package fileops

import "os"

func sameChangeIndicators(os.FileInfo, os.FileInfo) bool { return false }
