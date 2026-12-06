package commander

import "github.com/mushkevych/9ofm/commander/view"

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
