package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type EditorPage struct {
	*tview.Box
	viewport   *editorViewport
	exitButton *tview.Button
}

func NewEditorPage(text string, exit func()) *EditorPage {
	page := &EditorPage{
		Box:        tview.NewBox(),
		viewport:   newEditorViewport(text),
		exitButton: tview.NewButton("F10: EXIT"),
	}
	page.exitButton.SetSelectedFunc(exit)
	page.viewport.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyF10:
			exit()
			return nil
		}
		return event
	})
	return page
}

func (p *EditorPage) Focus(delegate func(tview.Primitive)) {
	if delegate != nil {
		delegate(p.viewport)
	}
}

func (p *EditorPage) GetFocusable() tview.Focusable {
	return p.viewport.GetFocusable()
}

func (p *EditorPage) SetRect(x, y, width, height int) {
	p.Box.SetRect(x, y, width, height)
	p.viewport.SetRect(x, y+1, width, max(0, height-2))
	p.exitButton.SetRect(x, y+max(0, height-1), min(width, 9), min(height, 1))
	switch {
	case width >= 9:
		p.exitButton.SetLabel("F10: EXIT")
	case width >= 4:
		p.exitButton.SetLabel("EXIT")
	default:
		p.exitButton.SetLabel("×")
	}
}

func (p *EditorPage) Draw(screen tcell.Screen) {
	if !p.GetVisible() {
		return
	}
	p.Box.Draw(screen)
	x, y, width, height := p.GetRect()
	if width <= 0 || height <= 0 {
		return
	}
	if height > 1 {
		tview.Print(screen, []byte("Editor preview"), x, y, width, tview.AlignLeft, tview.Styles.TitleColor)
	}
	p.viewport.Draw(screen)
	p.exitButton.Draw(screen)
}

func (p *EditorPage) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if p.viewport.dragging || p.viewport.InRect(event.Position()) {
			return p.viewport.MouseHandler()(action, event, focus)
		}
		if p.exitButton.InRect(event.Position()) {
			return p.exitButton.MouseHandler()(action, event, focus)
		}
		return false, nil
	})
}
