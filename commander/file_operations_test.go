package commander

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
)

func operationFixture(t *testing.T) (*Application, string, string) {
	t.Helper()
	return operationPanes(t, "right-entry")
}

func operationPanes(t *testing.T, rightEntry string) (*Application, string, string) {
	t.Helper()
	left, right := t.TempDir(), t.TempDir()
	paths := []string{filepath.Join(left, "left-entry")}
	if rightEntry != "" {
		paths = append(paths, filepath.Join(right, rightEntry))
	}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app, err := NewApplication(tview.NewApplication(), left, right)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app, left, right
}

func operationModal(t *testing.T, app *Application) *tview.Form {
	t.Helper()
	_, front := app.pages.GetFrontPage()
	modal, ok := front.(*view.Dialog)
	if !ok {
		t.Fatal("expected a confirmation dialog")
	}
	return modal.GetForm()
}

func pressOperationButton(app *Application, button *tview.Button) {
	event := tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)
	button.InputHandler()(event, app.tviewApp.SetFocus)
}

func TestFileOperationsFollowPaneFocus(t *testing.T) {
	app, _, right := operationFixture(t)
	leftTable := app.AlphaPanel.GraphicElement().(*tview.Table)
	rightTable := app.BetaPanel.GraphicElement().(*tview.Table)
	leftTable.Select(2, 0)
	rightTable.SetRect(0, 0, 40, 10)
	click := tcell.NewEventMouse(1, 2, tcell.Button1, tcell.ModNone)
	rightTable.MouseHandler()(tview.MouseLeftClick, click, app.tviewApp.SetFocus)
	rightTable.Select(2, 0)
	if err := app.BottomRow.F2(); err != nil {
		t.Fatal(err)
	}
	form := operationModal(t, app)
	if got := form.GetFormItem(0).(*tview.InputField).GetText(); got != "right-entry" {
		t.Fatalf("rename selected %q after focusing the right pane", got)
	}
	pressOperationButton(app, form.GetButton(1))
	if app.tviewApp.GetFocus() != rightTable {
		t.Fatal("cancel did not restore right pane focus")
	}
	if err := app.ToggleActiveFilePanel(); err != nil {
		t.Fatal(err)
	}
	if err := app.BottomRow.F5(); err != nil {
		t.Fatal(err)
	}
	form = operationModal(t, app)
	if got := form.GetFormItem(0).(*tview.InputField).GetText(); got != filepath.Join(right, "left-entry") {
		t.Fatalf("copy destination after Tab = %q", got)
	}
	pressOperationButton(app, form.GetButton(1))
}

func TestFileOperationsRejectNavigationAndEmptySelection(t *testing.T) {
	app, left, right := operationPanes(t, "")
	leftTable := app.AlphaPanel.GraphicElement().(*tview.Table)
	rightTable := app.BetaPanel.GraphicElement().(*tview.Table)
	for _, selection := range []struct {
		name string
		pane *tview.Table
		row  int
		want string
	}{
		{"parent row", leftTable, 1, "parent navigation"},
		{"no entry", rightTable, rightTable.GetRowCount(), "select a file or directory"},
	} {
		t.Run(selection.name, func(t *testing.T) {
			app.tviewApp.SetFocus(selection.pane)
			selection.pane.Select(selection.row, 0)
			for _, action := range []func() error{app.BottomRow.F2, app.BottomRow.F5, app.BottomRow.F6, app.BottomRow.F8} {
				if err := action(); err == nil || !strings.Contains(err.Error(), selection.want) {
					t.Fatalf("action returned %v, want %q", err, selection.want)
				}
			}
			if page, _ := app.pages.GetFrontPage(); page != mainPage {
				t.Fatalf("invalid selection opened %s", page)
			}
		})
	}
	if entries, err := os.ReadDir(right); err != nil || len(entries) != 0 {
		t.Fatalf("right pane directory changed: %v, %v", entries, err)
	}
	assertOperationFile(t, filepath.Join(left, "left-entry"), "fixture")
}

func assertOperationFile(t *testing.T, path, want string) {
	t.Helper()
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("%s = %q, %v, want %q", path, data, err, want)
	}
}

func TestFileOperationsHandleDestinationCreatedDuringConfirmation(t *testing.T) {
	for _, key := range []tcell.Key{tcell.KeyF2, tcell.KeyF5, tcell.KeyF6} {
		t.Run(tcell.NewEventKey(key, "", tcell.ModNone).Name(), func(t *testing.T) {
			app, left, right := operationFixture(t)
			screen := operationScreen(t, app)
			pane := app.BetaPanel.GraphicElement().(*tview.Table)
			app.tviewApp.SetFocus(pane)
			pane.Select(2, 0)
			fileOperationKey(app, key)
			form := operationModal(t, app)
			form.GetFormItem(0).(*tview.InputField).SetText("occupied")
			directory := left
			if key == tcell.KeyF2 {
				directory = right
			}
			target := filepath.Join(directory, "occupied")
			if err := os.WriteFile(target, []byte("late arrival"), 0600); err != nil {
				t.Fatal(err)
			}
			pressOperationButton(app, form.GetButton(0))
			wantPage := "fileOperationError"
			if key == tcell.KeyF6 {
				wantPage = "formReplace"
			}
			if page, _ := app.pages.GetFrontPage(); page != wantPage {
				t.Fatalf("collision opened %q", page)
			}
			if key != tcell.KeyF6 {
				app.pages.Draw(screen)
				if got := operationDialogText(app, screen); !strings.Contains(got, "exist") {
					t.Fatalf("collision dialog = %q", got)
				}
			}
			fileOperationKey(app, tcell.KeyEscape)
			if app.tviewApp.GetFocus() != pane {
				t.Fatal("dismissing the error did not restore the source pane")
			}
			assertOperationFile(t, target, "late arrival")
			assertOperationFile(t, filepath.Join(right, "right-entry"), "fixture")
			assertOperationFile(t, filepath.Join(left, "left-entry"), "fixture")
		})
	}
}

func TestDeleteRejectsEntryReplacedBeforeConfirmationOpens(t *testing.T) {
	app, left, _ := operationFixture(t)
	path := filepath.Join(left, "left-entry")
	saved := filepath.Join(left, "saved")
	app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
	if err := os.Rename(path, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := app.BottomRow.F8(); err == nil || !strings.Contains(err.Error(), "changed since the pane was loaded") {
		t.Fatalf("delete returned %v for a stale pane entry", err)
	}
	if page, _ := app.pages.GetFrontPage(); page != mainPage {
		t.Fatalf("stale entry opened %q", page)
	}
	assertOperationFile(t, path, "replacement")
	assertOperationFile(t, saved, "fixture")

	if err := app.BottomRow.F8(); err != nil {
		t.Fatalf("delete after pane refresh: %v", err)
	}
	pressOperationButton(app, operationModal(t, app).GetButton(1))
	assertOperationFile(t, path, "replacement")
}

func TestFileOperationRechecksSourceBeforeConfirmation(t *testing.T) {
	for _, scenario := range []string{"removed", "replaced", "read-only context", "context changed"} {
		t.Run(scenario, func(t *testing.T) {
			app, left, right := operationFixture(t)
			path := filepath.Join(left, "left-entry")
			app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
			if err := app.BottomRow.F8(); err != nil {
				t.Fatal(err)
			}
			form := operationModal(t, app)
			want := "recheck operation source"
			switch scenario {
			case "removed":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "replaced":
				saved := filepath.Join(left, "saved")
				if err := os.Rename(path, saved); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
					t.Fatal(err)
				}
				want = "has been replaced"
			case "read-only context", "context changed":
				export := model.NewReadOnlyFilesystemSession(fstest.MapFS{})
				if err := app.switchFilesystem(export, "/", "/"); err != nil {
					t.Fatal(err)
				}
				if scenario == "context changed" {
					if err := app.switchFilesystem(model.NewLocalFilesystemSession(), left, right); err != nil {
						t.Fatal(err)
					}
				}
				want = "filesystem context changed"
			}

			pressOperationButton(app, form.GetButton(0))
			if name, _ := app.pages.GetFrontPage(); name != "fileOperationError" {
				t.Fatalf("confirmation did not show an error, front page = %q", name)
			}
			screen := operationScreen(t, app)
			app.pages.Draw(screen)
			if got := operationDialogText(app, screen); !strings.Contains(got, want) {
				t.Fatalf("error dialog missing %q", want)
			}
			pressOperationButton(app, operationModal(t, app).GetButton(0))
			if scenario != "removed" {
				if _, err := os.Stat(path); err != nil {
					t.Fatalf("confirmation modified the live entry: %v", err)
				}
			}
		})
	}
}

func TestMkdirUsesCapturedPaneWithoutSelection(t *testing.T) {
	app, left, right := operationPanes(t, "")
	pane := app.BetaPanel.GraphicElement().(*tview.Table)
	app.tviewApp.SetFocus(pane)
	pane.Select(pane.GetRowCount(), 0)
	if err := app.BottomRow.F7(); err != nil {
		t.Fatal(err)
	}
	form := operationModal(t, app)
	form.GetFormItem(0).(*tview.InputField).SetText("new-directory")
	app.tviewApp.SetFocus(app.AlphaPanel.GraphicElement())
	pressOperationButton(app, form.GetButton(0))
	if info, err := os.Stat(filepath.Join(right, "new-directory")); err != nil || !info.IsDir() {
		t.Fatalf("captured pane did not receive directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(left, "new-directory")); !os.IsNotExist(err) {
		t.Fatalf("mkdir used the subsequently focused pane: %v", err)
	}
}

func TestRemoveUsesCapturedSelection(t *testing.T) {
	app, left, right := operationFixture(t)
	table := app.AlphaPanel.GraphicElement().(*tview.Table)
	table.Select(2, 0)
	if err := app.BottomRow.F8(); err != nil {
		t.Fatal(err)
	}
	form := operationModal(t, app)
	table.Select(1, 0)
	app.tviewApp.SetFocus(app.BetaPanel.GraphicElement())
	pressOperationButton(app, form.GetButton(0))
	if _, err := os.Stat(filepath.Join(left, "left-entry")); !os.IsNotExist(err) {
		t.Fatalf("captured entry was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(right, "right-entry")); err != nil {
		t.Fatalf("remove affected the subsequently focused pane: %v", err)
	}
}

func TestCopyUsesEditedDestinationAndRefreshesPanes(t *testing.T) {
	app, left, right := operationFixture(t)
	app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
	if err := app.BottomRow.F5(); err != nil {
		t.Fatal(err)
	}
	form := operationModal(t, app)
	form.GetFormItem(0).(*tview.InputField).SetText("edited-destination")
	pressOperationButton(app, form.GetButton(0))

	for _, path := range []string{filepath.Join(left, "left-entry"), filepath.Join(right, "edited-destination")} {
		if data, err := os.ReadFile(path); err != nil || string(data) != "fixture" {
			t.Fatalf("%s = %q, %v", path, data, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(right, "left-entry")); !os.IsNotExist(err) {
		t.Fatalf("copy used the initial destination: %v", err)
	}
	if got := string(app.BetaPanel.GraphicElement().(*tview.Table).GetCell(2, 0).Text); got != "edited-destination" {
		t.Fatalf("destination pane first entry = %q after copy", got)
	}
}

func TestFailedSecondPaneLoadPreservesPendingCopy(t *testing.T) {
	app, left, right := operationFixture(t)
	pane := app.BetaPanel.GraphicElement().(*tview.Table)
	app.tviewApp.SetFocus(pane)
	pane.Select(2, 0)
	fileOperationKey(app, tcell.KeyF5)
	form := operationModal(t, app)
	field := form.GetFormItem(0).(*tview.InputField)
	if got := field.GetText(); got != filepath.Join(left, "right-entry") {
		t.Fatalf("copy from right pane proposed %q", got)
	}

	candidate := model.NewReadOnlyFilesystemSession(fstest.MapFS{"valid/foreign": {}})
	err := app.switchFilesystem(candidate, "/valid", "/missing")
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "panel B") {
		t.Fatalf("second pane load returned %v", err)
	}
	if app.AlphaPanel.GetPwd() != left || app.BetaPanel.GetPwd() != right {
		t.Fatal("failed context switch changed a pane path")
	}
	if page, _ := app.pages.GetFrontPage(); page != "formCopy" || app.tviewApp.GetFocus() != field {
		t.Fatal("failed context switch interrupted the pending copy")
	}
	field.SetText("copied-from-right")
	pressOperationButton(app, form.GetButton(0))
	if page, _ := app.pages.GetFrontPage(); page != mainPage || app.tviewApp.GetFocus() != pane {
		t.Fatal("confirmation did not return to the right pane")
	}
	assertOperationFile(t, filepath.Join(left, "left-entry"), "fixture")
	assertOperationFile(t, filepath.Join(left, "copied-from-right"), "fixture")
	assertOperationFile(t, filepath.Join(right, "right-entry"), "fixture")
	leftTable := app.AlphaPanel.GraphicElement().(*tview.Table)
	if got := string(leftTable.GetCell(2, 0).Text); got != "copied-from-right" {
		t.Fatalf("left pane first entry = %q after copy", got)
	}
	if got := string(pane.GetCell(2, 0).Text); got != "right-entry" {
		t.Fatalf("right pane first entry = %q after copy", got)
	}
}

func TestRenameUnchangedThenRefreshBothPanes(t *testing.T) {
	app, left, _ := operationFixture(t)
	if err := app.switchFilesystem(model.NewLocalFilesystemSession(), left, left); err != nil {
		t.Fatal(err)
	}
	table := app.AlphaPanel.GraphicElement().(*tview.Table)
	table.Select(2, 0)
	if err := app.BottomRow.F2(); err != nil {
		t.Fatal(err)
	}
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	if data, err := os.ReadFile(filepath.Join(left, "left-entry")); err != nil || string(data) != "fixture" {
		t.Fatalf("unchanged rename damaged the source: %q, %v", data, err)
	}
	if err := app.BottomRow.F2(); err != nil {
		t.Fatal(err)
	}
	form := operationModal(t, app)
	form.GetFormItem(0).(*tview.InputField).SetText("renamed")
	pressOperationButton(app, form.GetButton(0))
	for _, panel := range []*tview.Table{table, app.BetaPanel.GraphicElement().(*tview.Table)} {
		if got := string(panel.GetCell(2, 0).Text); got != "renamed" {
			t.Fatalf("pane entry = %q after rename", got)
		}
	}
}

func operationScreen(t *testing.T, app *Application) tcell.Screen {
	t.Helper()
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 99, Y: 24})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	w, h := screen.Size()
	app.pages.SetRect(0, 0, w, h)
	return screen
}

func operationDialogText(app *Application, screen tcell.Screen) string {
	_, dialog := app.pages.GetFrontPage()
	x, y, w, h := dialog.GetRect()
	var text strings.Builder
	for row := y + 1; row < y+h-1; row++ {
		for column := x + 1; column < x+w-1; column++ {
			cell, _, _ := screen.Get(column, row)
			text.WriteString(cell)
		}
		text.WriteByte(' ')
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

func fileOperationKey(app *Application, key tcell.Key) {
	event := tcell.NewEventKey(key, "", tcell.ModNone)
	if event = app.tviewApp.GetInputCapture()(event); event != nil {
		if focus := app.tviewApp.GetFocus(); focus != nil {
			if handler := focus.InputHandler(); handler != nil {
				handler(event, app.tviewApp.SetFocus)
			}
		}
	}
}

func clickFileOperation(app *Application, x, y int) {
	event := tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone)
	app.pages.MouseHandler()(tview.MouseLeftClick, event, app.tviewApp.SetFocus)
}

func TestFooterShortcutsAndClicksShareActions(t *testing.T) {
	for _, method := range []string{"keyboard", "mouse"} {
		t.Run(method, func(t *testing.T) {
			app, _, _ := operationFixture(t)
			screen := operationScreen(t, app)
			pane := app.AlphaPanel.GraphicElement().(*tview.Table)
			pane.Select(2, 0)
			viewed, edited := false, false
			app.BottomRow.SetFileActions(func() { viewed = true }, func() { edited = true })
			for i, name := range []string{
				"formRename", mainPage, mainPage, "formCopy", "formMove", "formMkdir", "formRmdir", mainPage, "formQuit",
			} {
				app.pages.Draw(screen)
				if method == "keyboard" {
					fileOperationKey(app, tcell.KeyF2+tcell.Key(i))
				} else {
					x, y, w, _ := app.BottomRow.GraphicElement().(*view.ActionBar).ActionRect(tcell.KeyF2 + tcell.Key(i))
					if w > 0 {
						clickFileOperation(app, x+w/2, y)
					} else if i != 7 {
						t.Fatalf("missing F%d slot", i+2)
					}
				}
				if front, _ := app.pages.GetFrontPage(); front != name {
					t.Fatalf("F%d opened %q, want %q", i+2, front, name)
				}
				if name != mainPage {
					fileOperationKey(app, tcell.KeyEscape)
					if app.tviewApp.GetFocus() != pane {
						t.Fatalf("Escape from F%d did not restore the pane", i+2)
					}
				}
			}
			if !viewed || !edited {
				t.Fatal("view or edit action did not run")
			}
		})
	}
}

func TestFileModalKeepsPaneFocusAndBlocksOtherActions(t *testing.T) {
	app, _, _ := operationFixture(t)
	screen := operationScreen(t, app)
	pane := app.BetaPanel.GraphicElement().(*tview.Table)
	app.tviewApp.SetFocus(pane)
	pane.Select(2, 0)

	fileOperationKey(app, tcell.KeyF2)
	form := operationModal(t, app)
	field := form.GetFormItem(0).(*tview.InputField)
	if app.tviewApp.GetFocus() != field {
		t.Fatal("rename did not focus its input field")
	}
	fileOperationKey(app, tcell.KeyTab)
	if app.tviewApp.GetFocus() == pane || app.tviewApp.GetFocus() == app.AlphaPanel.GraphicElement() {
		t.Fatal("Tab escaped the confirmation")
	}
	for _, key := range []tcell.Key{tcell.KeyF3, tcell.KeyF7, tcell.KeyF10, tcell.KeyCtrlE, tcell.KeyCtrlC} {
		fileOperationKey(app, key)
	}
	app.pages.Draw(screen)
	clickFileOperation(app, 1, 4)
	x, y, w, _ := app.BottomRow.GraphicElement().GetRect()
	clickFileOperation(app, x+w-2, y)
	if name, _ := app.pages.GetFrontPage(); name != "formRename" {
		t.Fatalf("another action escaped the confirmation: %q", name)
	}
	if app.activeFilePanel != app.BetaPanel {
		t.Fatal("click behind the modal moved pane focus")
	}
	pressOperationButton(app, form.GetButton(1))
	if app.tviewApp.GetFocus() != pane {
		t.Fatal("Cancel did not restore the right pane")
	}

	fileOperationKey(app, tcell.KeyF10)
	pressOperationButton(app, operationModal(t, app).GetButton(1))
	if name, _ := app.pages.GetFrontPage(); name != mainPage || app.tviewApp.GetFocus() != pane {
		t.Fatal("Cancel from Quit did not restore the main page and right pane")
	}
}

func TestInvalidFileOperationShowsErrorForKeyAndClick(t *testing.T) {
	app, _, _ := operationFixture(t)
	screen := operationScreen(t, app)
	for _, method := range []string{"keyboard", "mouse"} {
		app.AlphaPanel.GraphicElement().(*tview.Table).Select(1, 0)
		app.pages.Draw(screen)
		if method == "keyboard" {
			fileOperationKey(app, tcell.KeyF8)
		} else {
			x, y, w, _ := app.BottomRow.GraphicElement().(*view.ActionBar).ActionRect(tcell.KeyF8)
			clickFileOperation(app, x+w/2, y)
		}
		if name, _ := app.pages.GetFrontPage(); name != "fileOperationError" {
			t.Fatalf("%s did not open the file error dialog: %q", method, name)
		}
		app.pages.Draw(screen)
		if got := operationDialogText(app, screen); !strings.Contains(got, "parent navigation") {
			t.Fatalf("%s did not show the invalid selection reason", method)
		}
		fileOperationKey(app, tcell.KeyEscape)
	}
}

func TestMoveBetweenPanesAndCancelConfirmation(t *testing.T) {
	app, left, right := operationFixture(t)
	leftPane := app.AlphaPanel.GraphicElement().(*tview.Table)
	rightPane := app.BetaPanel.GraphicElement().(*tview.Table)
	for _, tc := range []struct {
		source, target *tview.Table
		from, to       string
	}{
		{leftPane, rightPane, filepath.Join(left, "left-entry"), filepath.Join(right, "left-entry")},
		{rightPane, leftPane, filepath.Join(right, "right-entry"), filepath.Join(left, "right-entry")},
	} {
		app.tviewApp.SetFocus(tc.source)
		for row := 2; row < tc.source.GetRowCount(); row++ {
			if string(tc.source.GetCell(row, 0).Text) == filepath.Base(tc.from) {
				tc.source.Select(row, 0)
				break
			}
		}
		fileOperationKey(app, tcell.KeyF6)
		fileOperationKey(app, tcell.KeyEscape)
		assertOperationFile(t, tc.from, "fixture")
		if _, err := os.Lstat(tc.to); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("destination after canceled Move: %v", err)
		}
		fileOperationKey(app, tcell.KeyF6)
		form := operationModal(t, app)
		if got := form.GetFormItem(0).(*tview.InputField).GetText(); got != tc.to {
			t.Fatalf("Move destination = %q, want %q", got, tc.to)
		}
		pressOperationButton(app, form.GetButton(0))
		if page, _ := app.pages.GetFrontPage(); page != mainPage {
			t.Fatalf("Move opened %q", page)
		}
		assertOperationFile(t, tc.to, "fixture")
		if _, err := os.Lstat(tc.from); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("source after Move: %v", err)
		}
		for pane, present := range map[*tview.Table]bool{tc.source: false, tc.target: true} {
			found := false
			for row := 2; row < pane.GetRowCount(); row++ {
				if string(pane.GetCell(row, 0).Text) == filepath.Base(tc.from) {
					found = true
				}
			}
			if found != present {
				t.Fatalf("pane %q contains moved entry: %v, want %v", pane.GetTitle(), found, present)
			}
		}
	}
}

func TestReplaceRequiresSeparateConfirmation(t *testing.T) {
	app, left, right := operationFixture(t)
	t.Setenv("9OFM_RECOVERY_DIR", filepath.Join(t.TempDir(), "recovery"))
	source, target := filepath.Join(left, "left-entry"), filepath.Join(right, "right-entry")
	if err := os.WriteFile(source, []byte("incoming"), 0600); err != nil {
		t.Fatal(err)
	}
	screen := operationScreen(t, app)
	app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
	for _, confirm := range []bool{false, true} {
		fileOperationKey(app, tcell.KeyF6)
		form := operationModal(t, app)
		form.GetFormItem(0).(*tview.InputField).SetText(target)
		if form.GetButtonCount() != 2 {
			t.Fatalf("Move prompt has %d buttons, want OK and Cancel", form.GetButtonCount())
		}
		if confirm {
			pressOperationButton(app, form.GetButton(0))
		} else {
			app.pages.Draw(screen)
			x, y, w, _ := form.GetButton(0).GetRect()
			clickFileOperation(app, x+w/2, y)
		}
		if page, _ := app.pages.GetFrontPage(); page != "formReplace" {
			t.Fatalf("Replace opened %q", page)
		}
		assertOperationFile(t, source, "incoming")
		assertOperationFile(t, target, "fixture")
		if !confirm {
			fileOperationKey(app, tcell.KeyEscape)
			continue
		}
		pressOperationButton(app, operationModal(t, app).GetButton(0))
		if page, _ := app.pages.GetFrontPage(); page != mainPage {
			t.Fatalf("confirming Replace opened %q", page)
		}
	}
	assertOperationFile(t, target, "incoming")
	if _, err := os.Lstat(source); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("source after Replace: %v", err)
	}
}

func TestMoveRefusesOccupiedDirectory(t *testing.T) {
	app, left, right := operationPanes(t, "")
	source, target := filepath.Join(left, "tree"), filepath.Join(right, "tree")
	for _, dir := range []string{source, target} {
		if err := os.MkdirAll(filepath.Join(dir, "nested"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "nested", "marker"), []byte(dir), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.AlphaPanel.Refresh(); err != nil {
		t.Fatal(err)
	}
	pane := app.AlphaPanel.GraphicElement().(*tview.Table)
	for row := 1; row < pane.GetRowCount(); row++ {
		pane.Select(row, 0)
		if node := app.AlphaPanel.GetSelectedFileNode(); node != nil && node.AbsPath() == source {
			break
		}
	}
	if node := app.AlphaPanel.GetSelectedFileNode(); node == nil || node.AbsPath() != source {
		t.Fatalf("expected to select %q, got %v", source, node)
	}
	fileOperationKey(app, tcell.KeyF6)
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	if page, _ := app.pages.GetFrontPage(); page != "fileOperationError" {
		t.Fatalf("occupied directory opened %q", page)
	}
	for _, dir := range []string{source, target} {
		assertOperationFile(t, filepath.Join(dir, "nested", "marker"), dir)
	}
}

func TestRemoveConfirmationResizesSafely(t *testing.T) {
	app, left, _ := operationFixture(t)
	screen := operationScreen(t, app)
	app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
	fileOperationKey(app, tcell.KeyF8)
	form := operationModal(t, app)
	if !form.GetButton(1).HasFocus() {
		t.Fatal("remove confirmation did not focus Cancel")
	}
	app.pages.Draw(screen)
	_, dialog := app.pages.GetFrontPage()
	x, y, w, h := dialog.GetRect()
	if x < 0 || y < 0 || x+w > 99 || y+h > 24 {
		t.Fatalf("dialog outside screen: %d,%d %dx%d", x, y, w, h)
	}

	capture := app.tviewApp.GetMouseCapture()
	bx, by, _, _ := form.GetButton(0).GetRect()
	event := tcell.NewEventMouse(bx, by, tcell.Button1, tcell.ModNone)
	capture(event, tview.MouseLeftDown)
	app.pages.SetRect(0, 0, 12, 4)
	app.tviewApp.GetAfterResizeFunc()(12, 4)
	app.pages.Draw(screen)
	if click, _ := capture(event, tview.MouseLeftClick); click != nil {
		t.Fatal("resize allowed a click begun in the previous layout")
	}
	fileOperationKey(app, tcell.KeyEnter)
	if page, _ := app.pages.GetFrontPage(); page != "formRmdir" {
		t.Fatalf("Enter activated a hidden command: %s", page)
	}
	app.pages.SetRect(0, 0, 99, 24)
	app.pages.Draw(screen)
	if !form.GetButton(1).HasFocus() {
		t.Fatal("resize changed the focused button")
	}
	fileOperationKey(app, tcell.KeyEscape)
	if _, err := os.Stat(filepath.Join(left, "left-entry")); err != nil {
		t.Fatalf("file changed while resizing the confirmation: %v", err)
	}
}
