package view

import (
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func TestEditorPageViewportAndFooter(t *testing.T) {
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 12})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)

	const text = "\tfirst line\nsecond line\nthird line\nfourth line\nfifth line\n"
	page := NewEditorPage(text, func() {})
	focus := func(p tview.Primitive) { p.Focus(nil) }
	page.Focus(focus)
	page.SetRect(2, 2, 20, 5)
	screen.Put(2, 7, "#", tcell.StyleDefault)
	page.Draw(screen)

	row := func(x, y, width int) string {
		var text strings.Builder
		for i := 0; i < width; i++ {
			cell, _, _ := screen.Get(x+i, y)
			text.WriteString(cell)
		}
		return strings.TrimSpace(text.String())
	}
	if got := row(2, 2, 20); got != "Editor preview" {
		t.Fatalf("header = %q", got)
	}
	if got := row(2, 3, 20); got != "first line" {
		t.Fatalf("initial viewport = %q", got)
	}

	handler := page.viewport.InputHandler()
	handler(tcell.NewEventKey(tcell.KeyBacktab, "", tcell.ModNone), focus)
	handler(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone), focus)
	if got := page.viewport.view.Buf.String(); got != text {
		t.Fatalf("preview changed to %q", got)
	}
	wheel := tcell.NewEventMouse(3, 3, tcell.WheelDown, tcell.ModNone)
	if consumed, _ := page.MouseHandler()(tview.MouseScrollDown, wheel, focus); !consumed {
		t.Fatal("viewport did not handle the wheel")
	}
	page.Draw(screen)
	if got := row(2, 3, 20); got != "fourth line" {
		t.Fatalf("scrolled viewport = %q", got)
	}
	if got := row(2, 6, 9); got != "F10: EXIT" {
		t.Fatalf("footer after scrolling = %q", got)
	}
	if got := row(2, 7, 1); got != "#" {
		t.Fatalf("content outside the page = %q", got)
	}

	page.SetRect(2, 2, 4, 2)
	page.Draw(screen)
	if got := row(2, 3, 4); got != "EXIT" {
		t.Fatalf("narrow footer = %q", got)
	}
	page.SetRect(2, 2, 1, 1)
	page.Draw(screen)
	if got := row(2, 2, 1); got != "×" {
		t.Fatalf("single-cell footer = %q", got)
	}
	page.SetRect(2, 2, 1, 3)
	page.Draw(screen)
	if got := row(2, 4, 1); got != "×" {
		t.Fatalf("footer with a single-cell viewport = %q", got)
	}
	page.SetRect(2, 2, 0, 0)
	page.Draw(screen)
}
