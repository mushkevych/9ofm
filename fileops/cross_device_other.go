//go:build !linux && !darwin

package fileops

func isCrossDevice(error) bool { return false }
