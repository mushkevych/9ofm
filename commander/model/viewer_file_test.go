package model

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestReadViewerFile(t *testing.T) {
	files := fstest.MapFS{
		"src/text":    {Data: []byte("日本語\r\n")},
		"src/empty":   {},
		"src/nul":     {Data: []byte("text\x00")},
		"src/invalid": {Data: []byte{0xff}},
		"src/bare-cr": {Data: []byte("a\rb")},
		"src/pipe":    {Mode: fs.ModeNamedPipe},
		"dev/cons":    {Data: []byte("generated")},
	}
	session := NewReadOnlyFilesystemSession(files)
	for _, tt := range []struct {
		path  string
		limit int64
		data  string
		err   string
	}{
		{"/src/text", 11, "日本語\r\n", ""},
		{"/src/text", 10, "", "text limit"},
		{"/src/empty", 1, "", ""},
		{"/src/nul", 20, "", "requires UTF-8"},
		{"/src/invalid", 20, "", "requires UTF-8"},
		{"/src/bare-cr", 20, "", "LF or CRLF"},
		{"/src/pipe", 20, "", "regular files"},
		{"/src", 20, "", "instead of a directory"},
		{"/src/missing", 20, "", "does not exist"},
		{"/dev/cons", 20, "", "disabled"},
		{"src/text", 20, "", "under /"},
	} {
		t.Run(tt.path+"/"+tt.err, func(t *testing.T) {
			data, err := session.ReadViewerFile(tt.path, tt.limit)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("got %v, want error containing %q", err, tt.err)
				}
			} else if err != nil || string(data) != tt.data {
				t.Fatalf("got %q, %v, want %q", data, err, tt.data)
			}
		})
	}
}

type generatedFile struct{ fs.File }

func (f generatedFile) Stat() (fs.FileInfo, error) {
	info, err := f.File.Stat()
	if err != nil {
		return nil, err
	}
	return zeroSizeInfo{FileInfo: info}, nil
}

type zeroSizeInfo struct{ fs.FileInfo }

func (zeroSizeInfo) Size() int64 { return 0 }

type generatedFS struct{ fs.FS }

func (f generatedFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return generatedFile{File: file}, nil
}

func TestReadViewerFileBoundsGeneratedContents(t *testing.T) {
	root := generatedFS{FS: fstest.MapFS{"generated": {Data: []byte("excess")}}}
	_, err := ReadViewerFile(root, "generated", 4)
	if err == nil || !strings.Contains(err.Error(), "text limit") {
		t.Fatalf("expected text limit error, got %v", err)
	}
}

func TestReadEditorFileRejectsSpecialModes(t *testing.T) {
	for _, mode := range []fs.FileMode{fs.ModeAppend, fs.ModeExclusive, fs.ModeTemporary} {
		t.Run(mode.String(), func(t *testing.T) {
			root := fstest.MapFS{"special": {Mode: mode | 0o600, Data: []byte("source")}}
			if _, err := readTextFile(root, "special", 64, true); err == nil {
				t.Fatal("editing opened a special file")
			}
			if _, err := ReadViewerFile(root, "special", 64); err != nil {
				t.Fatalf("viewing a regular file with special mode bits: %v", err)
			}
		})
	}
}
