package view

import (
	"fmt"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type EditorPage struct {
	*tview.Box
	viewport                                                                    *editorViewport
	title                                                                       string
	status                                                                      string
	query                                                                       string
	search                                                                      func(string, func(string))
	replace                                                                     func(string, func(string, string))
	save                                                                        func()
	saveUnavailable                                                             bool
	saveButton, searchButton, replaceButton, nextButton, prevButton, exitButton *tview.Button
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

func NewFileEditor(path, text string, search func(string, func(string)), replace func(string, func(string, string)), exit func()) (*EditorPage, error) {
	page := NewFileViewer(path, text, search, exit)
	page.title = "EDIT — " + path
	if err := page.viewport.enableEditing(text, func(status string) { page.status = status }); err != nil {
		return nil, err
	}
	page.replace = replace
	page.replaceButton = tview.NewButton("F4: REPLACE")
	page.replaceButton.SetSelectedFunc(page.openReplace)
	return page, nil
}

func (p *EditorPage) SetSaveAction(save func(), unavailable error) {
	p.save = save
	if unavailable != nil {
		p.saveUnavailable = true
		return
	}
	p.saveButton = tview.NewButton("F2: SAVE")
	p.saveButton.SetSelectedFunc(save)
}

func (p *EditorPage) EditedBytes() []byte {
	return p.viewport.view.Buf.Bytes(p.viewport.edit.crlf)
}

func (p *EditorPage) MarkSaved() {
	p.viewport.edit.baseline = []byte(p.viewport.view.Buf.String())
	p.viewport.edit.dirty = false
	p.status = "Saved"
}

func (p *EditorPage) Dirty() bool {
	return p.viewport.edit != nil && p.viewport.edit.dirty
}

func (p *EditorPage) openReplace() {
	p.replace(p.query, func(query, replacement string) {
		if query == "" {
			p.status = "Enter text to replace"
			return
		}
		count, err := p.viewport.replaceAll(query, replacement)
		p.status = fmt.Sprintf("Replaced %d matches", count)
		if err != nil {
			p.status = err.Error()
		} else {
			p.query = query
		}
	})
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
		if !event.Pressed() {
			return nil
		}
		if event.Key() == tcell.KeyRune && event.Modifiers() == tcell.ModCtrl && len(event.Str()) == 1 {
			ch := event.Str()[0]
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
				event = tcell.NewEventKey(tcell.KeyRune, event.Str(), tcell.ModCtrl)
			}
		}
		switch event.Key() {
		case tcell.KeyEscape, tcell.KeyF10:
			exit()
			return nil
		case tcell.KeyF2, tcell.KeyCtrlS:
			if page.save != nil {
				page.save()
			}
			return nil
		}
		if event.Key() == tcell.KeyF4 && page.replace != nil {
			page.openReplace()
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
		if p.saveButton != nil {
			p.saveButton.SetLabel("F2: SAVE")
			if width < 27 {
				p.saveButton.SetLabel("SAVE")
				searchLabel = "FIND"
				if width >= 8 {
					exitLabel = "EXIT"
				} else if width >= 5 {
					exitLabel = "×"
				}
			}
		}
		p.searchButton.SetLabel(searchLabel)
		remaining := width - len([]rune(exitLabel))
		for _, button := range p.footerOptions() {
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
		if p.saveUnavailable {
			title = "[SAVE UNAVAILABLE] " + title
		}
		if p.status != "" {
			title = p.status + " — " + title
		}
		if p.Dirty() {
			title = "[MOD] " + title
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
	return append(p.footerOptions(), p.exitButton)
}

func (p *EditorPage) footerOptions() []*tview.Button {
	if p.searchButton == nil {
		return nil
	}
	if p.saveButton != nil {
		return []*tview.Button{p.saveButton, p.searchButton, p.replaceButton, p.nextButton, p.prevButton}
	}
	if p.replaceButton != nil {
		return []*tview.Button{p.searchButton, p.replaceButton, p.nextButton, p.prevButton}
	}
	return []*tview.Button{p.searchButton, p.nextButton, p.prevButton}
}
