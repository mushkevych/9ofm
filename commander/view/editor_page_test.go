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

func TestFileViewerSearchAndReadOnlyInput(t *testing.T) {
	const original = "\t日本語\r\n[needle] one\r\n[needle] two\r\n"
	var searchOpened int
	viewer := NewFileViewer("/sample", original, func(query string, submit func(string)) {
		searchOpened++
		submit("[needle]")
	}, func() {})
	viewer.SetRect(0, 0, 40, 6)
	viewport := viewer.viewport
	before := viewport.view.Buf.SaveString(true)
	if before != original {
		t.Fatalf("buffer round trip = %q", before)
	}
	focus := func(p tview.Primitive) { p.Focus(nil) }
	viewer.Focus(focus)
	key := func(k tcell.Key, str string) {
		viewport.InputHandler()(tcell.NewEventKey(k, str, tcell.ModNone), focus)
	}
	checkLine := func(line int) {
		t.Helper()
		if cursor := viewport.view.Cursor; cursor.Y != line || !cursor.HasSelection() {
			t.Fatalf("match cursor = %v, want a selection on line %d", cursor.Loc, line)
		}
	}
	key(tcell.KeyF3, "")
	checkLine(1)
	key(tcell.KeyF7, "")
	checkLine(2)
	key(tcell.KeyF7, "")
	checkLine(1)
	key(tcell.KeyF8, "")
	checkLine(2)

	// Click visible Search, Next, and Previous buttons.
	for i, button := range []*tview.Button{viewer.searchButton, viewer.nextButton, viewer.prevButton} {
		x, y, _, _ := button.GetRect()
		event := tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone)
		if consumed, _ := viewer.MouseHandler()(tview.MouseLeftClick, event, focus); !consumed {
			t.Fatalf("footer button %d did not handle the click", i)
		}
		checkLine([]int{1, 2, 1}[i])
	}
	if searchOpened != 2 {
		t.Fatalf("search opened %d times, want keyboard and mouse", searchOpened)
	}

	for _, k := range []tcell.Key{
		tcell.KeyBacktab, tcell.KeyBackspace, tcell.KeyDelete, tcell.KeyEnter,
		tcell.KeyTab, tcell.KeyCtrlX, tcell.KeyCtrlK, tcell.KeyCtrlV,
		tcell.KeyCtrlZ, tcell.KeyCtrlY, tcell.KeyCtrlS, tcell.KeyF4,
	} {
		key(k, "")
	}
	key(tcell.KeyRune, "pasted text")
	if got := viewport.view.Buf.SaveString(true); got != before || viewport.view.Buf.Modified() {
		t.Fatalf("viewer mutation changed the buffer to %q", got)
	}
	viewer.query = "missing"
	key(tcell.KeyF7, "")
	if !strings.Contains(viewer.status, "No matches") {
		t.Fatalf("missing search status = %q", viewer.status)
	}
}
