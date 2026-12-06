package commander

import (
	"os"
	"path/filepath"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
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
