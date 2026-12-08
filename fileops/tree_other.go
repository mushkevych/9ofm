//go:build !linux && !plan9

package fileops

func checkTreeBoundary(string, string) error { return nil }
