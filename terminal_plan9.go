package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/tty"
)

func configureTerminal(app *tview.Application) error {
	// vt exports WINCH and XPIXELS along with its character dimensions.
	if os.Getenv("WINCH") == "" || os.Getenv("XPIXELS") == "" {
		return nil
	}
	cons, err := os.OpenFile("/dev/cons", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	device := &plan9VT{ReadWriteCloser: cons}
	screen, err := tcell.NewTerminfoScreenFromTty(device, tcell.OptNegotiation(false))
	if err != nil {
		_ = device.Close()
		return err
	}
	if err := screen.Init(); err != nil {
		_ = device.Close()
		return err
	}
	app.SetScreen(plan9VTScreen{Screen: screen})
	return nil
}

type plan9VTScreen struct{ tcell.Screen }

func (plan9VTScreen) Plan9VTPalette() {}

type plan9VT struct {
	io.ReadWriteCloser
	control *os.File
	stop    chan struct{}
	done    chan struct{}
}

func (vt *plan9VT) Start() error {
	if vt.control != nil {
		return nil
	}
	control, err := os.OpenFile("/dev/consctl", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err := control.WriteString("rawon"); err != nil {
		_ = control.Close()
		return fmt.Errorf("enable raw mode: %w", err)
	}
	vt.control = control
	return nil
}

func (vt *plan9VT) Drain() error {
	return nil
}

func (vt *plan9VT) Stop() error {
	if vt.control == nil {
		return nil
	}
	_, err := vt.control.WriteString("rawoff")
	closeErr := vt.control.Close()
	vt.control = nil
	return errors.Join(err, closeErr)
}

func (vt *plan9VT) Close() error {
	vt.NotifyResize(nil)
	return errors.Join(vt.Stop(), vt.ReadWriteCloser.Close())
}

var cursorShapeSequence = regexp.MustCompile("\x1b\\[[0-6] q")

func (vt *plan9VT) Write(data []byte) (int, error) {
	// vt does not recognize DECSCUSR and paints its trailing q in the grid.
	if !bytes.Contains(data, []byte(" q")) || !cursorShapeSequence.Match(data) {
		return vt.ReadWriteCloser.Write(data)
	}
	output := cursorShapeSequence.ReplaceAll(data, nil)
	if len(output) != 0 {
		n, err := vt.ReadWriteCloser.Write(output)
		if err != nil {
			return 0, err
		}
		if n != len(output) {
			return 0, io.ErrShortWrite
		}
	}
	return len(data), nil
}

func (vt *plan9VT) WindowSize() (tty.WindowSize, error) {
	// vt updates /env in its shared environment group. Go's environment
	// snapshot retains the launch values.
	return tty.WindowSize{
		Width:  vtDimension("TCELL_COLS", "/env/COLS", 80),
		Height: vtDimension("TCELL_LINES", "/env/LINES", 24),
	}, nil
}

func vtDimension(override, path string, fallback int) int {
	if n := positiveInt(os.Getenv(override)); n > 0 {
		return n
	}
	data, _ := os.ReadFile(path)
	if n := positiveInt(string(data)); n > 0 {
		return n
	}
	return fallback
}

func positiveInt(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return max(0, n)
}

func (vt *plan9VT) NotifyResize(notify chan<- bool) {
	// Poll vt's published size instead of opening rio's blocking wctl reader.
	if vt.stop != nil {
		close(vt.stop)
		<-vt.done
		vt.stop, vt.done = nil, nil
	}
	if notify == nil {
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	vt.stop, vt.done = stop, done
	initial, _ := vt.WindowSize()
	go func() {
		defer close(done)
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		previous := initial
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				size, err := vt.WindowSize()
				if err != nil || size == previous {
					continue
				}
				previous = size
				select {
				case notify <- true:
				default:
				}
			}
		}
	}()
}
