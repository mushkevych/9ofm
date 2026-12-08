//go:build !plan9

package commander

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/view"
)

func (app *Application) addNamespaceHeader() {
	header := tview.NewBox()
	header.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		view.DrawLine(screen, x, y, width, " 9ofm | Current namespace: Local", app.theme.Header)
		return x, y, width, height
	})
	app.flexLayout.AddItem(header, 1, 0, false)
}

func RunNamespaceHelper(_ []string) bool { return false }
