package view

import (
	"fmt"
	"strconv"
	"strings"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type EditorPage struct {
	*tview.Box
	viewport        *editorViewport
	theme           Theme
	title           string
	status          string
	query           string
	search          func(string, func(string))
	replace         func(string, func(string, string))
	gotoLine        func(int, func(string))
	save, exit      func()
	saveUnavailable bool
	bar             *ActionBar
}

func NewEditorPage(text string, exit func()) *EditorPage {
	return newEditorPage("Editor preview", "", text, exit)
}

func NewFileViewer(path, text string, search func(string, func(string)), exit func()) *EditorPage {
	page := newEditorPage("VIEW [RO] — "+path, path, text, exit)
	page.search = search
	page.updateActions()
	return page
}

func NewFileEditor(path, text string, search func(string, func(string)), replace func(string, func(string, string)), exit func()) (*EditorPage, error) {
	page := NewFileViewer(path, text, search, exit)
	page.title = "EDIT — " + path
	if err := page.viewport.enableEditing(text, func(status string) { page.status = status }); err != nil {
		return nil, err
	}
	page.replace = replace
	page.updateActions()
	return page, nil
}

func (p *EditorPage) SetSaveAction(save func(), unavailable error) {
	p.save = save
	p.saveUnavailable = unavailable != nil
	p.updateActions()
}

func (p *EditorPage) SetGoToAction(prompt func(int, func(string))) {
	p.gotoLine = prompt
	p.updateActions()
}

func (p *EditorPage) updateActions() {
	var actions []Action
	if p.save != nil {
		actions = append(actions, Action{Key: tcell.KeyF2, Label: "F2 Save", ShortLabel: "F2 Save", Run: p.save, Enabled: func() bool { return !p.saveUnavailable }})
	}
	if p.search != nil {
		actions = append(actions, Action{Key: tcell.KeyF3, Label: "F3 Search", ShortLabel: "F3 Find", Run: p.openSearch})
	}
	if p.replace != nil {
		actions = append(actions, Action{Key: tcell.KeyF4, Label: "F4 Replace", ShortLabel: "F4 Repl", Run: p.openReplace})
	}
	if p.gotoLine != nil {
		actions = append(actions, Action{Key: tcell.KeyF5, Label: "F5 Goto", ShortLabel: "F5 Go", Run: p.openGoTo})
	}
	if p.search != nil {
		actions = append(actions,
			Action{Key: tcell.KeyF7, Label: "F7 Next", Run: func() { p.find(true) }},
			Action{Key: tcell.KeyF8, Label: "F8 Prev", Run: func() { p.find(false) }},
		)
	}
	actions = append(actions, Action{Key: tcell.KeyF10, Label: "F10 Exit", ShortLabel: "Exit", Run: p.exit})
	p.bar.SetActions(actions...)
}

func (p *EditorPage) openGoTo() {
	p.gotoLine(p.viewport.view.Cursor.Y+1, func(input string) {
		lines := p.viewport.view.Buf.LinesNum()
		line, err := strconv.Atoi(strings.TrimSpace(input))
		if err != nil || line < 1 || line > lines {
			p.status = fmt.Sprintf("Enter a line from 1 to %d", lines)
			return
		}
		p.viewport.goToLine(line)
		p.status = ""
	})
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

func newEditorPage(title, path, text string, exit func()) *EditorPage {
	page := &EditorPage{
		Box:      tview.NewBox(),
		viewport: newEditorViewport(path, text),
		title:    title,
		exit:     exit,
		bar:      NewActionBar(Graphite(16)),
	}
	page.SetTheme(Graphite(16))
	page.updateActions()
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
		key := event.Key()
		switch key {
		case tcell.KeyEscape:
			key = tcell.KeyF10
		case tcell.KeyCtrlS:
			key = tcell.KeyF2
		case tcell.KeyCtrlF:
			key = tcell.KeyF3
		case tcell.KeyCtrlG:
			key = tcell.KeyF5
		}
		if page.bar.HandleKey(key) || key == tcell.KeyF2 {
			return nil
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
	p.bar.SetRect(x, y+max(0, height-1), width, min(height, 1))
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
		if p.viewport.view.Buf.Path != "" {
			cursor := p.viewport.view.Cursor
			title += fmt.Sprintf("  Ln %d/%d, Col %d", cursor.Y+1, p.viewport.view.Buf.LinesNum(), cursor.X+1)
		}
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
	p.bar.Draw(screen)
}

func (p *EditorPage) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if p.viewport.dragging || p.viewport.InRect(event.Position()) {
			return p.viewport.MouseHandler()(action, event, focus)
		}
		return p.bar.MouseHandler()(action, event, focus)
	})
}

func (p *EditorPage) SetTheme(theme Theme) {
	p.theme = theme
	p.bar.Theme = theme
}
