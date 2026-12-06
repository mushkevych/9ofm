package model

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"runtime"
	"strings"
	"unicode/utf8"
)

const DefaultViewerLimit int64 = 4 << 20

func (s FilesystemSession) ReadViewerFile(logicalPath string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(logicalPath, "/") {
		return nil, fmt.Errorf("expected a path under /")
	}
	reader, ok := s.root.(interface {
		ReadViewerFile(string, int64) ([]byte, error)
	})
	if !ok {
		return nil, fmt.Errorf("this filesystem session does not support file reads")
	}
	return reader.ReadViewerFile(filesystemPath(path.Clean(logicalPath)), limit)
}

func (r fsDirectoryReader) ReadViewerFile(name string, limit int64) ([]byte, error) {
	return ReadViewerFile(r.FS, name, limit)
}

func ReadViewerFile(root fs.FS, name string, limit int64) ([]byte, error) {
	if limit <= 0 || limit == math.MaxInt64 {
		return nil, fmt.Errorf("invalid viewer byte limit")
	}
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("invalid filesystem path")
	}
	top, _, _ := strings.Cut(name, "/")
	switch top {
	case "dev", "proc":
		return nil, fmt.Errorf("viewing files in /%s is disabled", top)
	}
	if runtime.GOOS == "linux" && top == "sys" {
		return nil, fmt.Errorf("viewing files in /sys is disabled")
	}
	if runtime.GOOS == "plan9" {
		switch top {
		case "net", "net.alt", "srv", "env":
			return nil, fmt.Errorf("viewing files in /%s is disabled", top)
		}
		switch path.Base(name) {
		case "ctl", "cons", "consctl", "wctl", "event":
			return nil, fmt.Errorf("viewing %s files is disabled", path.Base(name))
		}
	}
	info, err := fs.Lstat(root, name)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("select a file instead of a directory")
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("viewing is limited to regular files")
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("file exceeds the %d-byte viewer limit", limit)
	}

	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err = file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("viewing is limited to regular files")
	}
	if info.Size() > limit {
		_ = file.Close()
		return nil, fmt.Errorf("file exceeds the %d-byte viewer limit", limit)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds the %d-byte viewer limit", limit)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("viewing requires UTF-8 text without NUL bytes")
	}
	for offset := 0; offset < len(data); {
		index := bytes.IndexByte(data[offset:], '\r')
		if index < 0 {
			break
		}
		offset += index + 1
		if offset == len(data) || data[offset] != '\n' {
			return nil, fmt.Errorf("viewing requires LF or CRLF line endings")
		}
	}
	return data, nil
}
