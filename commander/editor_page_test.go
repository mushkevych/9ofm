package commander

import (
	"os"
	"path/filepath"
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
	key(tcell.KeyCtrlS, "")
	key(tcell.KeyF2, "")
	checkPage(fileEditorPage)
	key(tcell.KeyF10, "")
	checkPage(viewerDialogPage)
	key(tcell.KeyEnter, "")
	checkPage(fileEditorPage)
	if !editor.Dirty() {
		t.Fatal("Cancel lost buffered edits")
	}
	key(tcell.KeyEscape, "")
	dialog := checkPage(viewerDialogPage).(*viewerDialog)
	dialog.SetFocus(0)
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
