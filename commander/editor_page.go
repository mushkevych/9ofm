package commander

import (
	"errors"
	"fmt"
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
	focus := panel.GraphicElement()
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
		path string
		data []byte
		file *model.EditorFile
		err  error
	)
	if editing {
		path, file, data, err = panel.OpenSelectedEditorFile(limit)
	} else {
		path, data, err = panel.ReadSelectedFile(limit)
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
	closePage := func() {
		app.pages.SwitchToPage(mainPage)
		app.pages.RemovePage(pageName)
		app.tviewApp.SetFocus(focus)
		if file != nil {
			app.editorFile = nil
			if err := file.Close(); err != nil {
				app.showViewerError("Cannot close editor directory\n"+err.Error(), focus)
			}
		}
	}
	if editing {
		pageName = fileEditorPage
		save := func(closeAfter bool) {
			if err := file.SaveUnavailable(); err != nil {
				app.showViewerError(err.Error(), page)
				return
			}
			if !page.Dirty() {
				return
			}
			if err := file.Save(page.EditedBytes()); err != nil {
				app.showViewerError("Cannot save "+path+"\n"+err.Error(), page)
				return
			}
			page.MarkSaved()
			refreshErr := app.refreshSavedFile(path)
			var restore tview.Primitive = page
			if closeAfter {
				closePage()
				restore = focus
			}
			if refreshErr != nil {
				app.showViewerError("File saved. Refresh failed.\n"+refreshErr.Error(), restore)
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
	message := strings.TrimSpace(fmt.Sprintf("Cannot %s %s", action, path))
	app.showViewerError(message+"\n"+err.Error(), focus)
}

func (app *Application) confirmEditorExit(focus tview.Primitive, save, discard func()) {
	dialog := tview.NewModal()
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

func (app *Application) showEditorReplace(query string, submit func(string, string), focus tview.Primitive) {
	dialog := tview.NewModal()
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
	dialog := tview.NewModal()
	dialog.SetText(tview.Escape(message))
	dialog.AddButtons([]string{"OK"})
	dialog.SetDoneFunc(func(int, string) {
		app.closeViewerDialog(focus)
	})
	app.showViewerDialog(dialog)
}

func (app *Application) showViewerSearch(query string, submit func(string), focus tview.Primitive) {
	app.showEditorPrompt("Find literal text", "Search ", query, "Find", submit, focus)
}

func (app *Application) showEditorPrompt(title, label, value, action string, submit func(string), focus tview.Primitive) {
	dialog := tview.NewModal()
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

type viewerDialog struct {
	*tview.Modal
}

func (dialog *viewerDialog) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		_, capture := dialog.Modal.MouseHandler()(action, event, focus)
		return true, capture
	}
}

func (app *Application) showViewerDialog(modal *tview.Modal) {
	dialog := &viewerDialog{Modal: modal}
	app.pages.AddPage(viewerDialogPage, dialog, true, true)
	app.tviewApp.SetFocus(dialog)
}

func (app *Application) closeViewerDialog(focus tview.Primitive) {
	app.pages.RemovePage(viewerDialogPage)
	app.tviewApp.SetFocus(focus)
}
