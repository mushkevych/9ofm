package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type EditorPage struct {
	*tview.Box
	viewport                                         *editorViewport
	title                                            string
	status                                           string
	query                                            string
	search                                           func(string, func(string))
	searchButton, nextButton, prevButton, exitButton *tview.Button
}

func NewEditorPage(text string, exit func()) *EditorPage {
	return newEditorPage("Editor preview", text, exit)
}

func NewFileViewer(path, text string, search func(string, func(string)), exit func()) *EditorPage {
	page := newEditorPage("VIEW [RO] — "+path, text, exit)
	page.search = search
	page.searchButton = tview.NewButton("F3: SEARCH")
	page.nextButton = tview.NewButton("F7: NEXT")
	page.prevButton = tview.NewButton("F8: PREV")
	page.searchButton.SetSelectedFunc(page.openSearch)
	page.nextButton.SetSelectedFunc(func() { page.find(true) })
	page.prevButton.SetSelectedFunc(func() { page.find(false) })
	return page
}

func newEditorPage(title, text string, exit func()) *EditorPage {
	page := &EditorPage{
		Box:        tview.NewBox(),
		viewport:   newEditorViewport(text),
		title:      title,
		exitButton: tview.NewButton("F10: EXIT"),
	}
	page.exitButton.SetSelectedFunc(exit)
	page.viewport.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyF10:
			exit()
			return nil
		}
		if page.search != nil {
			switch event.Key() {
			case tcell.KeyF3, tcell.KeyCtrlF:
				page.openSearch()
				return nil
			case tcell.KeyF7, tcell.KeyF8:
				page.find(event.Key() == tcell.KeyF7)
				return nil
			}
		}
		return event
	})
	return page
}

func (p *EditorPage) openSearch() {
	p.search(p.query, func(query string) {
		if query != "" {
			p.query = query
			p.find(true)
		}
	})
}

func (p *EditorPage) find(down bool) {
	if p.query == "" {
		p.openSearch()
		return
	}
	found, err := p.viewport.find(p.query, down)
	p.status = ""
	if err != nil {
		p.status = err.Error()
	} else if !found {
		p.status = "No matches for " + p.query
	}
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
	footerY := y + max(0, height-1)
	rowHeight := min(height, 1)
	exitLabel := "×"
	if width >= 9 {
		exitLabel = "F10: EXIT"
	} else if width >= 4 {
		exitLabel = "EXIT"
	}
	if p.searchButton != nil {
		searchLabel := "SEARCH"
		if width >= 19 {
			searchLabel = "F3: SEARCH"
		} else if width < 15 {
			searchLabel = "FIND"
		}
		if width >= 8 && width < 13 {
			exitLabel = "EXIT"
		}
		remaining := width - len(exitLabel)
		for i, button := range []*tview.Button{p.searchButton, p.nextButton, p.prevButton} {
			if i == 0 {
				button.SetLabel(searchLabel)
			}
			size := len(button.GetLabel())
			if size > remaining {
				button.SetRect(x, footerY, 0, rowHeight)
				continue
			}
			button.SetRect(x, footerY, size, rowHeight)
			x += size
			remaining -= size
		}
	}
	p.exitButton.SetLabel(exitLabel)
	p.exitButton.SetRect(x, footerY, min(width, len([]rune(exitLabel))), rowHeight)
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
		title := p.title
		if p.status != "" {
			title = p.status + " — " + title
		}
		tview.Print(screen, []byte(tview.Escape(title)), x, y, width, tview.AlignLeft, tview.Styles.TitleColor)
	}
	p.viewport.Draw(screen)
	for _, button := range p.footerButtons() {
		button.Draw(screen)
	}
}

func (p *EditorPage) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if p.viewport.dragging || p.viewport.InRect(event.Position()) {
			return p.viewport.MouseHandler()(action, event, focus)
		}
		for _, button := range p.footerButtons() {
			if button.InRect(event.Position()) {
				return button.MouseHandler()(action, event, func(tview.Primitive) {})
			}
		}
		return false, nil
	})
}

func (p *EditorPage) footerButtons() []*tview.Button {
	if p.searchButton == nil {
		return []*tview.Button{p.exitButton}
	}
	return []*tview.Button{p.searchButton, p.nextButton, p.prevButton, p.exitButton}
}
