package view

import (
	"path/filepath"
	"strconv"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/malivvan/editor"
	editorruntime "github.com/malivvan/editor/runtime"
)

type editorViewport struct {
	*tview.Box
	view     *editor.View
	edit     *editBuffer
	dragging bool
}

var (
	_ tview.Primitive = (*editorViewport)(nil)
	_ editor.Screen   = (tcell.Screen)(nil)
)

// Use the bundled grammars verified for the viewer and editor.
var editorSyntax = func() *editor.RuntimeFiles {
	files := new(editor.RuntimeFiles)
	for _, name := range []string{"go", "c", "python2", "json", "yaml", "toml", "markdown", "ini"} {
		if file := editorruntime.Files.FindFile(editor.RTSyntax, name); file != nil {
			files.AddFile(editor.RTSyntax, file)
		}
	}
	return files
}()

func editorColors(theme Theme) editor.Colorscheme {
	base := theme.Content
	return editor.Colorscheme{
		"default":             base,
		"comment":             base.Foreground(color.Silver).Italic(true),
		"constant":            base.Foreground(color.Yellow),
		"identifier":          base.Foreground(color.Aqua),
		"statement":           base.Foreground(color.Fuchsia).Bold(true),
		"preproc":             base.Foreground(color.Fuchsia),
		"type":                base.Foreground(color.Lime),
		"special":             base.Foreground(color.Aqua),
		"symbol":              base.Foreground(color.Silver),
		"line-number":         theme.EditorGutter,
		"current-line-number": theme.EditorGutter.Foreground(theme.Content.GetForeground()).Bold(true),
		"selection":           theme.ActiveSelection,
	}
}

func newEditorViewport(path, text string) *editorViewport {
	// Only the basename is needed for syntax detection.
	name := ""
	if path != "" {
		name = filepath.Base(path)
	}
	buffer := editor.NewBufferFromString(text, name)
	buffer.Settings["ruler"] = false
	buffer.Settings["hidecursoronblur"] = true
	buffer.Settings["scrollmargin"] = float64(0)
	view := editor.NewView(buffer)
	view.Readonly = true
	view.SetAutocompleteProvider(nil)
	if path != "" {
		buffer.Settings["cursorline"] = false
		view.SetColorscheme(editorColors(Graphite(16)))
		if filepath.Ext(path) != ".rc" {
			view.SetRuntimeFiles(editorSyntax)
		}
	}
	return &editorViewport{Box: tview.NewBox(), view: view}
}

func (v *editorViewport) goToLine(line int) {
	cursor := v.view.Cursor
	cursor.ResetSelection()
	cursor.GotoLoc(editor.Loc{Y: line - 1})
	_, _, width, height := v.GetRect()
	if width > 0 && height > 0 {
		v.view.Relocate()
	}
}

func (v *editorViewport) find(query string, down bool) (bool, error) {
	buffer, cursor := v.view.Buf, v.view.Cursor
	start, end := buffer.Start(), buffer.End()
	from := cursor.Loc
	boundary := start
	if !down {
		boundary = end
		if cursor.HasSelection() {
			from = cursor.CurSelection[0]
		}
	}
	match, found, err := buffer.FindNext(query, start, end, from, down, false, true)
	if err == nil && !found && from != boundary {
		match, found, err = buffer.FindNext(query, start, end, boundary, down, false, true)
	}
	if err != nil || !found {
		return found, err
	}
	cursor.SetSelectionStart(match[0])
	cursor.SetSelectionEnd(match[1])
	cursor.OrigSelection = cursor.CurSelection
	cursor.GotoLoc(match[1])
	_, _, width, height := v.GetRect()
	if width > 0 && height > 0 {
		v.view.Relocate()
	}
	return true, nil
}

func (v *editorViewport) SetRect(x, y, width, height int) {
	_, _, _, previousHeight := v.GetRect()
	v.Box.SetRect(x, y, width, height)
	v.view.SetRect(x, y, width, height)
	v.updateRuler(width)
	if height > 0 && height != previousHeight {
		v.view.Topline = min(v.view.Topline, max(0, v.view.Buf.LinesNum()-height))
	}
}

func (v *editorViewport) updateRuler(width int) {
	// Keep at least one text cell when the gutter is visible.
	v.view.Buf.Settings["ruler"] = v.view.Buf.Path != "" &&
		width > len(strconv.Itoa(v.view.Buf.LinesNum()))+1
}

func (v *editorViewport) Draw(screen tcell.Screen) {
	if !v.GetVisible() {
		return
	}
	focused := v.HasFocus()
	v.view.SetFocus(focused)
	_, _, width, height := v.GetRect()
	if focused {
		screen.HideCursor()
	}
	if width > 0 && height > 0 {
		v.updateRuler(width)
		v.view.Draw(viewportScreen{
			Screen: screen, viewport: v, focused: focused, monochrome: screen.Colors() == 0,
		})
	}
}

func (v *editorViewport) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return v.WrapInputHandler(func(event *tcell.EventKey, _ func(tview.Primitive)) {
		_, _, width, height := v.GetRect()
		if width <= 0 || height <= 0 {
			return
		}
		if v.edit != nil {
			v.editKey(event)
			return
		}
		if event.Modifiers() != tcell.ModNone {
			return
		}
		switch event.Key() {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight,
			tcell.KeyHome, tcell.KeyEnd, tcell.KeyPgUp, tcell.KeyPgDn:
			v.view.HandleEvent(event)
		}
	})
}

func (v *editorViewport) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return v.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		switch action {
		case tview.MouseLeftDown:
			v.dragging = v.view.HandleMouseAction(editor.MouseLeftDown, event)
			if v.dragging {
				focus(v)
			}
			return v.dragging, nil
		case tview.MouseLeftUp:
			if v.dragging {
				v.dragging = false
				v.view.MouseLeftUp(event)
				return true, nil
			}
		case tview.MouseMove:
			if v.dragging {
				return v.view.HandleMouseAction(editor.MouseMove, event), nil
			}
		case tview.MouseScrollUp:
			return v.view.HandleMouseAction(editor.MouseScrollUp, event), nil
		case tview.MouseScrollDown:
			return v.view.HandleMouseAction(editor.MouseScrollDown, event), nil
		}
		return false, nil
	})
}

type viewportScreen struct {
	editor.Screen
	viewport   *editorViewport
	focused    bool
	monochrome bool
}

func (s viewportScreen) SetContent(x, y int, ch rune, combining []rune, style tcell.Style) {
	if s.viewport.InRect(x, y) {
		if s.monochrome {
			style = style.Foreground(color.Default).Background(color.Default)
		}
		s.Screen.SetContent(x, y, ch, combining, style)
	}
}

func (s viewportScreen) Get(x, y int) (string, tcell.Style, int) {
	if s.viewport.InRect(x, y) {
		return s.Screen.Get(x, y)
	}
	return "", tcell.StyleDefault, 0
}

func (s viewportScreen) ShowCursor(x, y int) {
	if s.focused && s.viewport.InRect(x, y) {
		s.Screen.ShowCursor(x, y)
	}
}

func (s viewportScreen) HideCursor() {
	if s.focused {
		s.Screen.HideCursor()
	}
}
