package model

import (
	"bytes"
	"errors"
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
	return readTextFile(root, name, limit, false)
}

func readTextFile(root fs.FS, name string, limit int64, editing bool) ([]byte, error) {
	if err := checkTextPath(name, limit); err != nil {
		return nil, err
	}
	info, err := fs.Lstat(root, name)
	if err != nil {
		return nil, err
	}
	if err := checkTextFile(info, limit, editing); err != nil {
		return nil, err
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
	if err := checkTextFile(info, limit, editing); err != nil {
		_ = file.Close()
		return nil, err
	}
	data, readErr := readTextBytes(file, limit)
	closeErr := file.Close()
	return data, errors.Join(readErr, closeErr)
}

func readTextBytes(file io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds the %d-byte text limit", limit)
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

func checkTextPath(name string, limit int64) error {
	if limit <= 0 || limit == math.MaxInt64 {
		return fmt.Errorf("invalid viewer byte limit")
	}
	if !fs.ValidPath(name) {
		return fmt.Errorf("invalid filesystem path")
	}
	top, _, _ := strings.Cut(name, "/")
	switch top {
	case "dev", "proc":
		return fmt.Errorf("viewing files in /%s is disabled", top)
	}
	if runtime.GOOS == "linux" && top == "sys" {
		return fmt.Errorf("viewing files in /sys is disabled")
	}
	if runtime.GOOS == "plan9" {
		switch top {
		case "net", "net.alt", "srv", "env", "fd":
			return fmt.Errorf("viewing files in /%s is disabled", top)
		}
		switch path.Base(name) {
		case "ctl", "cons", "consctl", "wctl", "event":
			return fmt.Errorf("viewing %s files is disabled", path.Base(name))
		}
	}
	return nil
}

func checkTextFile(info fs.FileInfo, limit int64, editing bool) error {
	mode := info.Mode()
	switch {
	case info.IsDir():
		return fmt.Errorf("select a file instead of a directory")
	case !mode.IsRegular():
		return fmt.Errorf("only regular files can be opened")
	case editing && mode&(fs.ModeAppend|fs.ModeExclusive|fs.ModeTemporary) != 0:
		return fmt.Errorf("this file has special mode bits and cannot be edited")
	case editing && mode.Perm()&0o222 == 0:
		return fmt.Errorf("this file has no write permission bits")
	case info.Size() > limit:
		return fmt.Errorf("file exceeds the %d-byte text limit", limit)
	}
	return nil
}
