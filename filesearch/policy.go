package filesearch

import (
	"runtime"
	"strings"
)

// Namespace identifies the path policy for the reader.
type Namespace uint8

const (
	HostNamespace Namespace = iota
	Plan9Namespace
)

func (n Namespace) excludes(absolute string) bool {
	top, _, _ := strings.Cut(strings.TrimPrefix(absolute, "/"), "/")
	if n == Plan9Namespace || runtime.GOOS == "plan9" {
		switch top {
		case "dev", "proc", "net", "net.alt", "srv", "env", "fd":
			return true
		}
		return false
	}
	switch top {
	case "dev", "proc":
		return true
	case "sys":
		return runtime.GOOS == "linux"
	}
	return false
}

const (
	directoryBatch  = 128
	maxErrorDetails = 100
)

type limits struct {
	depth, entries, directories, results int
}

var defaultLimits = limits{depth: 128, entries: 1_000_000, directories: 100_000, results: 100_000}

type Issue struct {
	Path string
	Err  error
}
