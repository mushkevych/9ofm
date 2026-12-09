package commander

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"
)

const editorPreviewPage = "editorPreview"

const editorPreviewText = `This preview contains a read-only buffer.
Use the arrow keys or Page Up and Page Down to navigate.
You can also scroll with the mouse.
`

func (app *Application) openEditorPreview() {
	previousFocus := app.tviewApp.GetFocus()
	page := view.NewEditorPage(editorPreviewText, func() {
		app.pages.SwitchToPage(mainPage)
		app.pages.RemovePage(editorPreviewPage)
		app.tviewApp.SetFocus(previousFocus)
	})
	page.SetTheme(app.theme)
	app.pages.AddAndSwitchToPage(editorPreviewPage, page, true)
	app.tviewApp.SetFocus(page)
}

const (
	fileViewerPage   = "fileViewer"
	fileEditorPage   = "fileEditor"
	viewerDialogPage = "viewerDialog"
)

func (app *Application) openFileViewer() {
	app.openSelectedText(false)
}

func (app *Application) openFileEditor() {
	app.openSelectedText(true)
}

func (app *Application) openSelectedText(editing bool) {
	if name, _ := app.pages.GetFrontPage(); name != mainPage {
		return
	}
	panel := app.activeFilePanel
	node := panel.GetSelectedFileNode()
	if node == nil {
		app.showFileError("", editing, fmt.Errorf("select a file"), panel.GraphicElement())
		return
	}
	app.openText(node.AbsPath(), editing, nil)
}

func (app *Application) openText(path string, editing bool, result *filesearch.Result) {
	from, _ := app.pages.GetFrontPage()
	focus := app.tviewApp.GetFocus()
	filesystem := app.filesystem
	searchSession := app.fileSearch.session
	if editing {
		if err := app.guardSearchMutation(); err != nil {
			app.showViewerError(err.Error(), focus)
			return
		}
	}
	limit := model.DefaultViewerLimit
	if value := os.Getenv("9OFM_VIEW_MAX_BYTES"); value != "" {
		var err error
		limit, err = strconv.ParseInt(value, 10, 64)
		if err != nil || limit <= 0 || limit == math.MaxInt64 {
			app.showViewerError("9OFM_VIEW_MAX_BYTES must be a positive byte limit.", focus)
			return
		}
	}
	var (
		data []byte
		file *model.EditorFile
		err  error
	)
	if result != nil {
		if err := filesystem.ValidateSearchResult(*result); err != nil {
			app.showFileError(path, editing, err, focus)
			return
		}
	}
	if editing {
		file, data, err = filesystem.OpenEditorFile(path, limit)
	} else {
		data, err = filesystem.ReadViewerFile(path, limit)
	}
	if err == nil && result != nil {
		err = filesystem.ValidateSearchResult(*result)
		if file != nil {
			if info := file.SnapshotInfo(); err == nil && info != nil && !result.MatchesSnapshot(info) {
				err = fmt.Errorf("search result changed while opening it")
			}
			if err != nil {
				err = errors.Join(err, file.Close())
			}
		}
	}
	if err != nil {
		app.showFileError(path, editing, err, focus)
		return
	}
	var page *view.EditorPage
	pageName := fileViewerPage
	search := func(query string, submit func(string)) {
		app.showViewerSearch(query, submit, page)
	}
	returnTo := func() tview.Primitive {
		if app.filesystem.ContextID() != filesystem.ContextID() ||
			(result != nil && app.fileSearch.session != searchSession) {
			return app.activeFilePanel.GraphicElement()
		}
		return focus
	}
	closePage := func() {
		app.pages.RemovePage(pageName)
		destination := from
		if result != nil && app.fileSearch.session != searchSession {
			destination = mainPage
		}
		app.pages.SwitchToPage(destination)
		restore := returnTo()
		app.tviewApp.SetFocus(restore)
		if file != nil {
			app.editorFile = nil
			if err := file.Close(); err != nil {
				app.showViewerError("Cannot close editor directory\n"+err.Error(), restore)
			}
		}
	}
	if editing {
		pageName = fileEditorPage
		save := func(closeAfter bool) {
			if app.filesystem.ContextID() != filesystem.ContextID() {
				app.showViewerError("The editor filesystem has been detached.", page)
				return
			}
			if err := file.SaveUnavailable(); err != nil {
				app.showViewerError(err.Error(), page)
				return
			}
			if !page.Dirty() {
				return
			}
			saveErr := file.Save(page.EditedBytes())
			var warning *model.EditorSaveWarning
			if saveErr != nil && !errors.As(saveErr, &warning) {
				app.showViewerError("Cannot save "+path+"\n"+saveErr.Error(), page)
				return
			}
			page.MarkSaved()
			refreshErr := app.refreshSavedFile(path)
			if result != nil && app.fileSearch.session == searchSession {
				app.refreshEditedResult(*result, file.SnapshotInfo())
			}
			var restore tview.Primitive = page
			if closeAfter {
				closePage()
				restore = returnTo()
			}
			if refreshErr != nil {
				refreshErr = fmt.Errorf("refresh failed: %w", refreshErr)
			}
			if err := errors.Join(saveErr, refreshErr); err != nil {
				app.showViewerError("File saved.\n"+err.Error(), restore)
			}
		}
		page, err = view.NewFileEditor(path, string(data), search, func(query string, submit func(string, string)) {
			app.showEditorReplace(query, submit, page)
		}, func() {
			if !page.Dirty() {
				closePage()
				return
			}
			var saveAndExit func()
			if file.SaveUnavailable() == nil {
				saveAndExit = func() { save(true) }
			}
			app.confirmEditorExit(page, saveAndExit, closePage)
		})
		if err != nil {
			app.showFileError(path, true, errors.Join(err, file.Close()), focus)
			return
		}
		page.SetSaveAction(func() { save(false) }, file.SaveUnavailable())
		app.editorFile = file
	} else {
		page = view.NewFileViewer(path, string(data), search, closePage)
	}
	page.SetGoToAction(func(line int, submit func(string)) {
		app.showEditorGoTo(line, submit, page)
	})
	page.SetTheme(app.theme)
	app.pages.AddAndSwitchToPage(pageName, page, true)
	app.tviewApp.SetFocus(page)
}

func (app *Application) showEditorGoTo(line int, submit func(string), focus tview.Primitive) {
	app.showEditorPrompt("Go to line", "Line ", strconv.Itoa(line), "Go", submit, focus)
}

func (app *Application) showFileError(path string, editing bool, err error, focus tview.Primitive) {
	action := "view"
	if editing {
		action = "edit"
	}
	message := strings.TrimSpace(fmt.Sprintf("Cannot %s %s", action, view.SingleLine(path)))
	app.showViewerError(message+"\n"+err.Error(), focus)
}

func (app *Application) confirmEditorExit(focus tview.Primitive, save, discard func()) {
	dialog := view.NewDialog(app.theme, app.theme.Warning)
	dialog.SetText("Unsaved changes")
	buttons := []string{"Discard", "Cancel"}
	if save != nil {
		buttons = []string{"Save", "Discard", "Cancel"}
	}
	dialog.AddButtons(buttons)
	dialog.SetFocus(len(buttons) - 1)
	dialog.SetDoneFunc(func(_ int, label string) {
		app.closeViewerDialog(focus)
		switch label {
		case "Save":
			save()
		case "Discard":
			discard()
		}
	})
	app.showViewerDialog(dialog)
}

func (app *Application) refreshSavedFile(path string) error {
	var err error
	for _, panel := range []*controller.FilePanelController{app.AlphaPanel, app.BetaPanel} {
		if panel.GetPwd() == filepath.Dir(path) {
			err = errors.Join(err, panel.RefreshKeepingSelection())
		}
	}
	return err
}

func (app *Application) refreshEditedResult(result filesearch.Result, info fs.FileInfo) {
	results := app.fileSearch.session.Report.Results
	for i := range results {
		if results[i].ContextID == result.ContextID && results[i].FullPath == result.FullPath {
			results[i].Info = info
			panel := app.fileSearch.results
			panel.SetSort(panel.SortOrder())
			return
		}
	}
}

func (app *Application) showEditorReplace(query string, submit func(string, string), focus tview.Primitive) {
	dialog := view.NewDialog(app.theme, app.theme.Content)
	dialog.SetText("Replace all literal matches")
	form := dialog.GetForm()
	form.AddInputField("Find ", query, 24, nil, nil)
	form.AddInputField("Replace with ", "", 24, nil, nil)
	find := form.GetFormItem(0).(*tview.InputField)
	replacement := form.GetFormItem(1).(*tview.InputField)
	dialog.AddButtons([]string{"Replace all", "Cancel"})
	dialog.SetDoneFunc(func(index int, _ string) {
		app.closeViewerDialog(focus)
		if index == 0 {
			submit(find.GetText(), replacement.GetText())
		}
	})
	app.showViewerDialog(dialog)
}

func (app *Application) showViewerError(message string, focus tview.Primitive) {
	dialog := view.NewDialog(app.theme, app.theme.Error)
	dialog.SetTitle("File error")
	dialog.SetText(tview.Escape(message))
	dialog.AddButtons([]string{"OK"})
	dialog.SetDoneFunc(func(int, string) {
		app.closeViewerDialog(focus)
	})
	app.showViewerDialog(dialog)
}

func (app *Application) showViewerSearch(query string, submit func(string), focus tview.Primitive) {
	app.showEditorPrompt("Find literal text", "Find ", query, "Find", submit, focus)
}

func (app *Application) showEditorPrompt(title, label, value, action string, submit func(string), focus tview.Primitive) {
	dialog := view.NewDialog(app.theme, app.theme.Content)
	dialog.SetText(title)
	dialog.GetForm().AddInputField(label, value, 24, nil, nil)
	field := dialog.GetForm().GetFormItem(0).(*tview.InputField)
	done := func(accepted bool) {
		app.closeViewerDialog(focus)
		if accepted {
			submit(field.GetText())
		}
	}
	field.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEnter {
			done(true)
			return nil
		}
		return event
	})
	dialog.AddButtons([]string{action, "Cancel"})
	dialog.SetDoneFunc(func(index int, _ string) { done(index == 0) })
	app.showViewerDialog(dialog)
}

func (app *Application) showViewerDialog(dialog *view.Dialog) {
	app.pages.AddPage(viewerDialogPage, dialog, true, true)
	app.tviewApp.SetFocus(dialog)
}

func (app *Application) closeViewerDialog(focus tview.Primitive) {
	app.pages.RemovePage(viewerDialogPage)
	app.tviewApp.SetFocus(focus)
}
