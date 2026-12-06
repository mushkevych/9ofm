package commander

import (
	"fmt"
	"math"
	"os"
	"strconv"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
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
	app.pages.AddAndSwitchToPage(editorPreviewPage, page, true)
	app.tviewApp.SetFocus(page)
}

const (
	fileViewerPage   = "fileViewer"
	viewerDialogPage = "viewerDialog"
)

func (app *Application) openFileViewer() {
	if name, _ := app.pages.GetFrontPage(); name != mainPage {
		return
	}
	panel := app.viewerPanel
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
	path, data, err := panel.ReadSelectedFile(limit)
	if err != nil {
		message := "Cannot open viewer"
		if path != "" {
			message = fmt.Sprintf("Cannot view %s", path)
		}
		app.showViewerError(message+"\n"+err.Error(), focus)
		return
	}
	var page *view.EditorPage
	page = view.NewFileViewer(path, string(data), func(query string, submit func(string)) {
		app.showViewerSearch(query, submit, page)
	}, func() {
		app.pages.SwitchToPage(mainPage)
		app.pages.RemovePage(fileViewerPage)
		app.tviewApp.SetFocus(focus)
	})
	app.pages.AddAndSwitchToPage(fileViewerPage, page, true)
	app.tviewApp.SetFocus(page)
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
	dialog := tview.NewModal()
	dialog.SetText("Find literal text")
	dialog.GetForm().AddInputField("Search ", query, 24, nil, nil)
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
	dialog.AddButtons([]string{"Find", "Cancel"})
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
