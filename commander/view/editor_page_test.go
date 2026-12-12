package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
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
	page := NewFileViewer("/sample", text, nil, func() {})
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
	if got := row(2, 2, 20); got != "VIEW [RO] — /sample" {
		t.Fatalf("header = %q", got)
	}
	if got := row(2, 3, 20); got != "1     first line" {
		t.Fatalf("initial viewport = %q", got)
	}

	handler := page.viewport.InputHandler()
	handler(tcell.NewEventKey(tcell.KeyBacktab, "", tcell.ModNone), focus)
	handler(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone), focus)
	if got := page.viewport.view.Buf.String(); got != text {
		t.Fatalf("viewer buffer changed to %q", got)
	}
	wheel := tcell.NewEventMouse(3, 3, tcell.WheelDown, tcell.ModNone)
	if consumed, _ := page.MouseHandler()(tview.MouseScrollDown, wheel, focus); !consumed {
		t.Fatal("viewport did not handle the wheel")
	}
	page.Draw(screen)
	if got := row(2, 3, 20); got != "4 fourth line" {
		t.Fatalf("scrolled viewport = %q", got)
	}
	if got := row(2, 6, 20); got != "F10 Exit" {
		t.Fatalf("footer after scrolling = %q", got)
	}
	if got := row(2, 7, 1); got != "#" {
		t.Fatalf("content outside the page = %q", got)
	}

	page.SetRect(2, 2, 4, 2)
	page.Draw(screen)
	if got := row(2, 3, 4); got != "Exit" {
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
	for i, slot := range viewer.bar.slots[:3] {
		x := slot.x
		_, y, _, _ := viewer.bar.GetRect()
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

func TestFileSyntaxAndGoToLine(t *testing.T) {
	for path, want := range map[string]string{
		"main.go": "go", "main.c": "c", "main.py": "python", "data.json": "json",
		"config.yaml": "yaml", "config.toml": "toml", "README.md": "markdown",
		"settings.ini": "ini", "script.rc": "Unknown", "notes.unknown": "Unknown",
	} {
		if got := newEditorViewport(path, "example").view.Buf.FileType(); got != want {
			t.Errorf("syntax for %s = %s, want %s", path, got, want)
		}
	}

	terminal := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 10})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptColors(16))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)

	const original = "package main\n\n// comment\nvar longVariableName = 42\n"
	page, err := NewFileEditor("/main.go", original, func(string, func(string)) {}, func(string, func(string, string)) {}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	input := "4"
	page.SetGoToAction(func(_ int, submit func(string)) { submit(input) })
	focus := func(p tview.Primitive) { p.Focus(nil) }
	page.Focus(focus)
	page.SetRect(0, 0, 80, 5)
	page.Draw(screen)
	line, _, _ := screen.Get(0, 1)
	keyword, keywordStyle, _ := screen.Get(2, 1)
	_, gapStyle, _ := screen.Get(9, 1)
	if line != "1" || keyword != "p" || keywordStyle.GetForeground() == gapStyle.GetForeground() {
		t.Fatalf("first line rendering = %q %q, keyword style %v, gap style %v", line, keyword, keywordStyle, gapStyle)
	}

	page.viewport.InputHandler()(tcell.NewEventKey(tcell.KeyF5, "", tcell.ModNone), focus)
	if got := page.viewport.view.Cursor.Y; got != 3 || page.viewport.view.Topline == 0 {
		t.Fatalf("F5 cursor line = %d, top = %d", got+1, page.viewport.view.Topline)
	}
	input = "2"
	x, y, _, _ := page.bar.ActionRect(tcell.KeyF5)
	event := tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone)
	if consumed, _ := page.MouseHandler()(tview.MouseLeftClick, event, focus); !consumed || page.viewport.view.Cursor.Y != 1 {
		t.Fatal("GOTO click did not jump to line 2")
	}

	page.SetRect(0, 0, 12, 5)
	input = "4"
	key := page.viewport.InputHandler()
	key(tcell.NewEventKey(tcell.KeyCtrlG, "", tcell.ModNone), focus)
	page.Draw(screen)
	key(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), focus)
	page.Draw(screen)
	row := 1 + page.viewport.view.Cursor.Y - page.viewport.view.Topline
	if digit, _, _ := screen.Get(10, row); digit != "2" {
		t.Fatalf("horizontal scrolling did not reveal the end of line 4: got %q", digit)
	}

	page.SetRect(0, 0, 1, 5)
	page.Draw(screen)
	input = "99"
	key(tcell.NewEventKey(tcell.KeyCtrlG, "", tcell.ModNone), focus)
	if page.viewport.view.Cursor.Y != 3 || page.status != "Enter a line from 1 to 5" {
		t.Fatalf("invalid jump moved the cursor or returned the wrong status: %q", page.status)
	}
	if page.Dirty() || string(page.EditedBytes()) != original {
		t.Fatal("highlighting or navigation modified the buffer")
	}
}

func BenchmarkViewerNearLimit(b *testing.B) {
	const name = "sample.go"
	const line = "var sample = 42 // fixture for the viewer performance check\n"
	text := strings.Repeat(line, int(model.DefaultViewerLimit)/len(line))
	dir := b.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		b.Fatal(err)
	}
	root := os.DirFS(dir)
	b.Run("OpenAndDraw", func(b *testing.B) {
		terminal := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
		screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptColors(16))
		if err != nil {
			b.Fatal(err)
		}
		if err := screen.Init(); err != nil {
			b.Fatal(err)
		}
		b.Cleanup(screen.Fini)
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		for b.Loop() {
			data, err := model.ReadViewerFile(root, name, model.DefaultViewerLimit)
			if err != nil {
				b.Fatal(err)
			}
			page := NewFileViewer(name, string(data), func(string, func(string)) {}, func() {})
			page.SetRect(0, 0, 80, 24)
			page.Draw(screen)
		}
	})
	b.Run("SearchMissing", func(b *testing.B) {
		viewport := newEditorViewport(name, text)
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		for b.Loop() {
			if found, err := viewport.find("unmatchedMarker", true); found || err != nil {
				b.Fatalf("search for missing marker returned %t, %v", found, err)
			}
		}
	})
}

func TestEditorChromePreservesStateAcrossResize(t *testing.T) {
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 120, Y: 48})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptColors(16))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)

	path := "/" + strings.Repeat("長い/", 40) + "main.go"
	page, err := NewFileEditor(path, "first\nneedle\nlast\n", func(_ string, submit func(string)) {
		submit("needle")
	}, nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	focus := func(p tview.Primitive) { p.Focus(nil) }
	page.Focus(focus)
	page.SetRect(0, 0, 120, 48)
	if err := page.viewport.paste("unsaved "); err != nil {
		t.Fatal(err)
	}
	page.viewport.updateDirty()
	page.bar.HandleKey(tcell.KeyF3)
	page.setStatus(strings.Repeat("message ", 30), warning)
	before := string(page.EditedBytes())
	cursor := page.viewport.view.Cursor
	location, selection := cursor.Loc, cursor.CurSelection
	var saves int
	page.SetSaveAction(func() { saves++ }, os.ErrPermission)
	for _, size := range [][2]int{{120, 48}, {80, 36}, {60, 20}, {1, 1}, {0, 0}, {120, 48}} {
		w, h := size[0], size[1]
		page.SetRect(0, 0, w, h)
		page.Draw(screen)
		if w >= 80 {
			header := screenRow(screen, 0, w)
			status := screenRow(screen, h-2, w)
			footer := screenRow(screen, h-1, w)
			if !strings.HasPrefix(header, "EDIT [MOD]") || !strings.HasSuffix(strings.TrimSpace(header), "main.go") ||
				!strings.Contains(status, "Ln 2/4  Col 7") || !strings.Contains(footer, "F10 Exit") {
				t.Fatalf("at %v: header %q, status %q, footer %q", size, header, status, footer)
			}
		}
	}
	page.bar.HandleKey(tcell.KeyF2)
	if string(page.EditedBytes()) != before || cursor.Loc != location || cursor.CurSelection != selection ||
		page.query != "needle" || !page.Dirty() || saves != 0 {
		t.Fatal("resize or disabled save changed editor state")
	}
}

func screenRow(screen tcell.Screen, y, width int) string {
	var row strings.Builder
	for x := 0; x < width; x++ {
		cell, _, _ := screen.Get(x, y)
		row.WriteString(cell)
	}
	return row.String()
}
