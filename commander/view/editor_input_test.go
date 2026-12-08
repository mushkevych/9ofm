package view

import (
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

func TestEditableBufferUndoAndRedo(t *testing.T) {
	for _, original := range []string{"", "\t日本語", "\t日本語\n", "\t日本語\r\n"} {
		t.Run(original, func(t *testing.T) {
			page, err := NewFileEditor("/text", original, nil, nil, func() {})
			if err != nil {
				t.Fatal(err)
			}
			page.SetRect(0, 0, 40, 6)
			viewport := page.viewport
			input := viewport.InputHandler()
			press := func(key tcell.Key, str string) {
				mod := tcell.ModNone
				if key == tcell.KeyCtrlZ || key == tcell.KeyCtrlY {
					mod = tcell.ModCtrl
				}
				input(tcell.NewEventKey(key, str, mod), func(tview.Primitive) {})
			}
			buffer := viewport.view.Buf
			check := func(want string, dirty bool) {
				t.Helper()
				got := buffer.SaveString(strings.Contains(original, "\r\n"))
				if got != want || page.Dirty() != dirty {
					t.Fatalf("buffer = %q, dirty = %t; want %q, %t", got, page.Dirty(), want, dirty)
				}
			}
			check(original, false)
			press(tcell.KeyRune, "界")
			check("界"+original, true)
			press(tcell.KeyCtrlZ, "")
			check(original, false)
			press(tcell.KeyCtrlY, "")
			check("界"+original, true)
			press(tcell.KeyBackspace, "")
			check(original, false)
		})
	}
}

func TestEditableBufferPasteAndReplace(t *testing.T) {
	const original = "\t対象 対象\r\n"
	var replaceOpened bool
	page, err := NewFileEditor("/text", original, nil, func(_ string, submit func(string, string)) {
		replaceOpened = true
		submit("対象", "$x")
	}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	page.SetRect(0, 0, 60, 6)
	viewport := page.viewport
	buffer := viewport.view.Buf
	if err := viewport.paste("é\r\n\t"); err != nil {
		t.Fatal(err)
	}
	viewport.updateDirty()
	if got := buffer.SaveString(true); got != "é\r\n\t"+original || !page.Dirty() {
		t.Fatalf("paste yielded %q, dirty = %t", got, page.Dirty())
	}
	if err := viewport.paste("invalid\rtext"); err == nil {
		t.Fatal("paste accepted a bare carriage return")
	}
	viewport.InputHandler()(tcell.NewEventKey(tcell.KeyCtrlZ, "", tcell.ModCtrl), func(tview.Primitive) {})
	if got := buffer.SaveString(true); got != original || page.Dirty() {
		t.Fatalf("undo yielded %q, dirty = %t", got, page.Dirty())
	}

	x, y, _, _ := page.bar.ActionRect(tcell.KeyF4)
	mouse := tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone)
	consumed, _ := page.MouseHandler()(tview.MouseLeftClick, mouse, func(tview.Primitive) {})
	if !consumed || !replaceOpened {
		t.Fatal("replace button did not dispatch")
	}
	if got := buffer.SaveString(true); got != "\t$x $x\r\n" || !page.Dirty() {
		t.Fatalf("replace yielded %q, dirty = %t", got, page.Dirty())
	}
	viewport.InputHandler()(tcell.NewEventKey(tcell.KeyCtrlZ, "", tcell.ModCtrl), func(tview.Primitive) {})
	if got := buffer.SaveString(true); got != original || page.Dirty() {
		t.Fatalf("undo replace yielded %q, dirty = %t", got, page.Dirty())
	}
}

func TestFileEditorRejectsMixedLineEndings(t *testing.T) {
	if _, err := NewFileEditor("/text", "first\r\nsecond\n", nil, nil, func() {}); err == nil {
		t.Fatal("editing accepted mixed line endings")
	}
}

func TestFileEditorRejectsCombiningMarks(t *testing.T) {
	const decomposed = "e\u0301"
	if _, err := NewFileEditor("/text", decomposed, nil, nil, func() {}); err == nil {
		t.Fatal("editing accepted a file with combining marks")
	}
	page, err := NewFileEditor("/text", "e", nil, nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	page.SetRect(0, 0, 40, 6)
	viewport := page.viewport
	if err := viewport.paste(decomposed); err == nil {
		t.Fatal("pasting accepted a combining mark")
	}
	viewport.InputHandler()(tcell.NewEventKey(tcell.KeyRune, "\u0301", tcell.ModNone), func(tview.Primitive) {})
	if got := viewport.view.Buf.String(); got != "e" || page.Dirty() {
		t.Fatalf("rejected input changed buffer to %q", got)
	}
}
