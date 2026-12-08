package commander

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/view"
)

type fileManagerLayout struct {
	*tview.Flex
	theme view.Theme
	exit  *view.ActionBar
}

func (layout *fileManagerLayout) Draw(screen tcell.Screen) {
	x, y, width, height := layout.GetRect()
	if width <= 0 || height <= 0 {
		return
	}
	if height >= 4 && width >= 2 {
		layout.Flex.Draw(screen)
		return
	}
	for row := 0; row < height-1; row++ {
		label := ""
		if row == 0 {
			label = view.SizeWarning
		}
		view.DrawLine(screen, x, y+row, width, label, layout.theme.Warning)
	}
	layout.exit.SetRect(x, y+height-1, width, 1)
	layout.exit.Draw(screen)
}

func (layout *fileManagerLayout) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		_, _, width, height := layout.GetRect()
		if width < 2 || height < 4 {
			// The normal Flex mouse capture does not run in this layout.
			return false, nil
		}
		return layout.Flex.MouseHandler()(action, event, focus)
	}
}
