package commander

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
)

func TestEditorPreviewRestoresCommander(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "selected.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	if err := app.ToggleActiveFilePanel(); err != nil {
		t.Fatal(err)
	}
	pane := app.BetaPanel.GraphicElement().(*tview.Table)
	pane.Select(2, 0)
	selected := app.BetaPanel.GetSelectedFileNode()
	capture := ui.GetInputCapture()
	for _, exit := range []string{"Escape", "F10", "mouse"} {
		t.Run(exit, func(t *testing.T) {
			if capture(tcell.NewEventKey(tcell.KeyCtrlE, "", tcell.ModNone)) != nil {
				t.Fatal("opening shortcut was forwarded")
			}
			name, page := app.pages.GetFrontPage()
			if name != editorPreviewPage || ui.GetFocus() == pane {
				t.Fatal("editor preview did not take focus")
			}
			page.SetRect(0, 0, 24, 5)
			for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyF8, tcell.KeyCtrlN, tcell.KeyCtrlE} {
				event := tcell.NewEventKey(key, "", tcell.ModNone)
				if capture(event) != event {
					t.Fatalf("key %v was intercepted by the commander", key)
				}
				ui.GetFocus().InputHandler()(event, ui.SetFocus)
			}

			if exit == "mouse" {
				event := tcell.NewEventMouse(3, 4, tcell.ButtonNone, tcell.ModNone)
				consumed, _ := page.MouseHandler()(tview.MouseLeftClick, event, ui.SetFocus)
				if !consumed {
					t.Fatal("exit button did not consume the click")
				}
			} else {
				key := tcell.KeyEscape
				if exit == "F10" {
					key = tcell.KeyF10
				}
				event := tcell.NewEventKey(key, "", tcell.ModNone)
				if capture(event) != event {
					t.Fatal("commander intercepted editor exit")
				}
				ui.GetFocus().InputHandler()(event, ui.SetFocus)
			}

			name, _ = app.pages.GetFrontPage()
			if name != mainPage || app.pages.HasPage(editorPreviewPage) || ui.GetFocus() != pane {
				t.Fatal("closing did not restore the commander and its prior focus")
			}
			if node := app.BetaPanel.GetSelectedFileNode(); node != selected {
				t.Fatal("closing changed the selected row")
			}
		})
	}
}

func TestF3ViewerUsesFocusedPaneSession(t *testing.T) {
	t.Setenv("9OFM_VIEW_MAX_BYTES", "64")
	local := t.TempDir()
	ui := tview.NewApplication()
	app, err := NewApplication(ui, local, local)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	virtual := fstest.MapFS{"left/source": {Data: []byte{0xff}}, "right/source": {Data: []byte("right")}}
	if err := app.switchFilesystem(model.NewReadOnlyFilesystemSession(virtual), "/left", "/right"); err != nil {
		t.Fatal(err)
	}
	pane := app.BetaPanel.GraphicElement().(*tview.Table)
	pane.Select(2, 0)
	ui.SetFocus(pane)
	key := func(k tcell.Key, str string) {
		event := tcell.NewEventKey(k, str, tcell.ModNone)
		if event = ui.GetInputCapture()(event); event != nil {
			ui.GetFocus().InputHandler()(event, ui.SetFocus)
		}
	}
	checkPage := func(want string) {
		t.Helper()
		if name, _ := app.pages.GetFrontPage(); name != want {
			t.Fatalf("front page = %q, want %q", name, want)
		}
	}

	key(tcell.KeyF3, "")
	checkPage(fileViewerPage)
	key(tcell.KeyF3, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyRune, "right")
	key(tcell.KeyEnter, "")
	checkPage(fileViewerPage)
	previousFocus := ui.GetFocus()
	key(tcell.KeyF5, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyEscape, "")
	checkPage(fileViewerPage)
	if ui.GetFocus() != previousFocus {
		t.Fatal("canceling go-to-line did not restore viewport focus")
	}
	key(tcell.KeyEscape, "")
	checkPage(mainPage)
	if ui.GetFocus() != pane || app.BetaPanel.GetSelectedFileNode().AbsPath() != "/right/source" {
		t.Fatal("keyboard exit did not restore the right pane")
	}

	terminal := vt.NewMockTerm(vt.MockOptSize{X: 90, Y: 10})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	footer := app.BottomRow.GraphicElement()
	footer.SetRect(0, 0, 90, 1)
	footer.Draw(screen)
	event := tcell.NewEventMouse(15, 0, tcell.ButtonNone, tcell.ModNone)
	footer.MouseHandler()(tview.MouseLeftClick, event, ui.SetFocus)
	checkPage(fileViewerPage)
	key(tcell.KeyF10, "")
	checkPage(mainPage)
	if ui.GetFocus() != pane {
		t.Fatal("mouse open did not retain the active pane")
	}

	pane.Select(1, 0)
	key(tcell.KeyF3, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyEscape, "")
	checkPage(mainPage)
	if ui.GetFocus() != pane {
		t.Fatal("closing the error dialog did not restore focus")
	}
}

func TestF4EditorExitAndPermissions(t *testing.T) {
	t.Setenv("9OFM_VIEW_MAX_BYTES", "64")
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	const original = "\t原文\r\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	pane := app.AlphaPanel.GraphicElement().(*tview.Table)
	pane.Select(2, 0)
	key := func(k tcell.Key, str string) {
		event := tcell.NewEventKey(k, str, tcell.ModNone)
		if event = ui.GetInputCapture()(event); event != nil {
			ui.GetFocus().InputHandler()(event, ui.SetFocus)
		}
	}
	checkPage := func(want string) tview.Primitive {
		t.Helper()
		name, page := app.pages.GetFrontPage()
		if name != want {
			t.Fatalf("front page = %q, want %q", name, want)
		}
		return page
	}
	key(tcell.KeyF4, "")
	editor := checkPage(fileEditorPage).(*view.EditorPage)
	editor.SetRect(0, 0, 60, 8)
	key(tcell.KeyRune, "新")
	if !editor.Dirty() {
		t.Fatal("typing did not mark the page modified")
	}
	key(tcell.KeyF10, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyEnter, "")
	checkPage(fileEditorPage)
	if !editor.Dirty() {
		t.Fatal("Cancel lost buffered edits")
	}
	key(tcell.KeyEscape, "")
	dialog := checkPage(viewerDialogPage).(*viewerDialog)
	discard := 0
	if app.editorFile.SaveUnavailable() == nil {
		discard = 1
	}
	dialog.SetFocus(discard)
	ui.SetFocus(dialog)
	key(tcell.KeyEnter, "")
	checkPage(mainPage)
	if ui.GetFocus() != pane || app.AlphaPanel.GetSelectedFileNode().AbsPath() != path {
		t.Fatal("discard did not restore pane focus and selection")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != original {
		t.Fatalf("source = %q, %v; want original bytes", got, err)
	}

	terminal := vt.NewMockTerm(vt.MockOptSize{X: 90, Y: 10})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	footer := app.BottomRow.GraphicElement()
	footer.SetRect(0, 0, 90, 1)
	footer.Draw(screen)
	event := tcell.NewEventMouse(25, 0, tcell.ButtonNone, tcell.ModNone)
	footer.MouseHandler()(tview.MouseLeftClick, event, ui.SetFocus)
	checkPage(fileEditorPage)
	key(tcell.KeyEscape, "")
	checkPage(mainPage)

	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	key(tcell.KeyF4, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyEscape, "")
	checkPage(mainPage)
	key(tcell.KeyF3, "")
	checkPage(fileViewerPage)
	key(tcell.KeyEscape, "")
	checkPage(mainPage)

	files := fstest.MapFS{"source": {Data: []byte(original)}}
	if err := app.switchFilesystem(model.NewReadOnlyFilesystemSession(files), "/", "/"); err != nil {
		t.Fatal(err)
	}
	pane.Select(2, 0)
	key(tcell.KeyF4, "")
	checkPage(viewerDialogPage)
}

func TestF4SaveRoutesAndConflicts(t *testing.T) {
	t.Setenv("9OFM_VIEW_MAX_BYTES", "64")
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	if err := os.WriteFile(path, []byte("原文\r\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	pane := app.AlphaPanel.GraphicElement().(*tview.Table)
	pane.Select(2, 0)
	key := func(k tcell.Key, str string, mod tcell.ModMask) {
		event := tcell.NewEventKey(k, str, mod)
		if event = ui.GetInputCapture()(event); event != nil {
			ui.GetFocus().InputHandler()(event, ui.SetFocus)
		}
	}
	checkPage := func(want string) tview.Primitive {
		t.Helper()
		name, page := app.pages.GetFrontPage()
		if name != want {
			t.Fatalf("front page = %q, want %q", name, want)
		}
		return page
	}
	checkDisk := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("source = %q, %v; want %q", got, err, want)
		}
	}

	key(tcell.KeyF4, "", tcell.ModNone)
	editor := checkPage(fileEditorPage).(*view.EditorPage)
	editor.SetRect(0, 0, 80, 8)
	key(tcell.KeyRune, "A", tcell.ModNone)
	if app.editorFile.SaveUnavailable() != nil {
		if runtime.GOOS != "plan9" {
			t.Skipf("save unavailable on test filesystem: %v", app.editorFile.SaveUnavailable())
		}
		key(tcell.KeyF2, "", tcell.ModNone)
		checkPage(viewerDialogPage)
		key(tcell.KeyEscape, "", tcell.ModNone)
		checkPage(fileEditorPage)
		if !editor.Dirty() {
			t.Fatal("unsupported save lost changes")
		}
		checkDisk("原文\r\n")
		key(tcell.KeyF10, "", tcell.ModNone)
		dialog := checkPage(viewerDialogPage).(*viewerDialog)
		if got := dialog.GetForm().GetButtonCount(); got != 2 {
			t.Fatalf("unsupported save offered %d exit choices", got)
		}
		return
	}

	key(tcell.KeyF2, "", tcell.ModNone)
	checkDisk("A原文\r\n")
	if editor.Dirty() {
		t.Fatal("F2 did not mark the saved version clean")
	}
	if node := app.AlphaPanel.GetSelectedFileNode(); node.AbsPath() != path || node.Data.FileInfo.Size != int64(len("A原文\r\n")) {
		t.Fatalf("refresh lost selection or size: %v", node)
	}
	key(tcell.KeyCtrlZ, "", tcell.ModCtrl)
	if !editor.Dirty() {
		t.Fatal("undo crossed the save baseline without marking the buffer dirty")
	}
	key(tcell.KeyCtrlY, "", tcell.ModCtrl)
	if editor.Dirty() {
		t.Fatal("redo to the saved bytes did not clear the dirty flag")
	}

	key(tcell.KeyRune, "B", tcell.ModNone)
	key(tcell.KeyCtrlS, "", tcell.ModCtrl)
	checkDisk("AB原文\r\n")
	key(tcell.KeyRune, "C", tcell.ModNone)
	event := tcell.NewEventMouse(1, 7, tcell.ButtonNone, tcell.ModNone)
	consumed, _ := editor.MouseHandler()(tview.MouseLeftClick, event, ui.SetFocus)
	if !consumed {
		t.Fatal("save button did not handle the click")
	}
	checkDisk("ABC原文\r\n")
	key(tcell.KeyRune, "D", tcell.ModNone)
	key(tcell.KeyEscape, "", tcell.ModNone)
	dialog := checkPage(viewerDialogPage).(*viewerDialog)
	dialog.SetFocus(0)
	ui.SetFocus(dialog)
	key(tcell.KeyEnter, "", tcell.ModNone)
	checkPage(mainPage)
	checkDisk("ABCD原文\r\n")
	if ui.GetFocus() != pane {
		t.Fatal("save-and-exit did not restore pane focus")
	}

	key(tcell.KeyF3, "", tcell.ModNone)
	checkPage(fileViewerPage)
	key(tcell.KeyF2, "", tcell.ModNone)
	key(tcell.KeyCtrlS, "", tcell.ModCtrl)
	checkPage(fileViewerPage)
	key(tcell.KeyEscape, "", tcell.ModNone)
	checkDisk("ABCD原文\r\n")

	key(tcell.KeyF4, "", tcell.ModNone)
	editor = checkPage(fileEditorPage).(*view.EditorPage)
	editor.SetRect(0, 0, 80, 8)
	key(tcell.KeyRune, "E", tcell.ModNone)
	if err := os.WriteFile(path, []byte("external"), 0o640); err != nil {
		t.Fatal(err)
	}
	key(tcell.KeyEscape, "", tcell.ModNone)
	dialog = checkPage(viewerDialogPage).(*viewerDialog)
	dialog.SetFocus(0)
	ui.SetFocus(dialog)
	key(tcell.KeyEnter, "", tcell.ModNone)
	checkPage(viewerDialogPage)
	key(tcell.KeyEscape, "", tcell.ModNone)
	checkPage(fileEditorPage)
	if !editor.Dirty() || string(editor.EditedBytes()) != "EABCD原文\r\n" {
		t.Fatal("failed save-and-exit lost buffered changes")
	}
	checkDisk("external")
}
