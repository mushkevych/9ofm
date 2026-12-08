package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPlan9VTFiltersCursorShape(t *testing.T) {
	device := new(terminalOutput)
	vt := &plan9VT{ReadWriteCloser: device}
	for _, input := range []string{"\x1b[?25h\x1b[0 q", "\x1b[6 q", "literal q \x1b[2;4H"} {
		if n, err := vt.Write([]byte(input)); err != nil || n != len(input) {
			t.Fatalf("write %q = (%d, %v)", input, n, err)
		}
	}
	if got := device.String(); got != "\x1b[?25hliteral q \x1b[2;4H" {
		t.Fatalf("vt output = %q", got)
	}
}

func TestPlan9VTReadsLiveDimensions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "COLS")
	t.Setenv("TCELL_COLS", "")
	for _, tc := range []struct {
		exported string
		width    int
	}{{"102", 102}, {"55", 55}, {"invalid", 80}} {
		if err := os.WriteFile(path, []byte(tc.exported), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := vtDimension("TCELL_COLS", path, 80); got != tc.width {
			t.Fatalf("width with COLS=%q = %d, want %d", tc.exported, got, tc.width)
		}
	}
	t.Setenv("TCELL_COLS", "60")
	if got := vtDimension("TCELL_COLS", path, 80); got != 60 {
		t.Fatalf("fixed width = %d, want 60", got)
	}
}

type terminalOutput struct {
	io.ReadWriteCloser
	output bytes.Buffer
}

func (device *terminalOutput) Write(data []byte) (int, error) {
	return device.output.Write(data)
}

func (device *terminalOutput) String() string {
	return device.output.String()
}
