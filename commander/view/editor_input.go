package view

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	"github.com/gdamore/tcell/v3"
	"github.com/malivvan/editor/util"
)

type editBuffer struct {
	baseline []byte
	crlf     bool
	dirty    bool
	status   func(string)
}

func (v *editorViewport) enableEditing(original string, status func(string)) error {
	buffer := v.view.Buf
	baseline := buffer.String()
	if err := validateEditorText(baseline); err != nil {
		return err
	}
	crlf := buffer.Settings["fileformat"] == "dos"
	if buffer.SaveString(crlf) != original {
		return fmt.Errorf("the file has mixed or unsupported line endings")
	}
	v.edit = &editBuffer{baseline: []byte(baseline), crlf: crlf, status: status}
	buffer.Settings["tabstospaces"] = false
	buffer.Settings["keepautoindent"] = true
	v.view.Readonly = false
	return nil
}

func (v *editorViewport) updateDirty() {
	buffer := v.view.Buf
	rest := v.edit.baseline
	for i := 0; i < buffer.LinesNum(); i++ {
		line, next, newline := bytes.Cut(rest, []byte{'\n'})
		if !bytes.Equal(buffer.LineBytes(i), line) || newline != (i < buffer.LinesNum()-1) {
			v.edit.dirty = true
			return
		}
		rest = next
	}
	v.edit.dirty = false
}

func (v *editorViewport) editKey(event *tcell.EventKey) {
	if !event.Pressed() {
		return
	}

	buffer := v.view.Buf
	undoBefore, redoBefore := buffer.UndoStack.Peek(), buffer.RedoStack.Peek()
	var err error
	switch event.Key() {
	case tcell.KeyCtrlS, tcell.KeyF2:
		return
	case tcell.KeyCtrlC, tcell.KeyCtrlX, tcell.KeyCtrlK:
		err = v.copySelection(event.Key())
	case tcell.KeyCtrlV:
		var text string
		text, err = clipboard.ReadAll()
		if err == nil {
			err = v.paste(text)
		}
		if err != nil {
			err = fmt.Errorf("cannot paste: %w", err)
		}
	case tcell.KeyRune:
		err = validateEditorText(event.Str())
		if err == nil {
			v.view.HandleEvent(event)
		}
	default:
		v.view.HandleEvent(event)
	}
	if err != nil {
		v.edit.status(err.Error())
	} else if undoBefore != buffer.UndoStack.Peek() || redoBefore != buffer.RedoStack.Peek() {
		v.updateDirty()
		v.edit.status("")
	}
}

func (v *editorViewport) copySelection(key tcell.Key) error {
	cursor := v.view.Cursor
	previous := *cursor
	if key == tcell.KeyCtrlK {
		cursor.SelectLine()
	}
	if !cursor.HasSelection() {
		return nil
	}
	if err := clipboard.WriteAll(cursor.GetSelection()); err != nil {
		cursor.Goto(previous)
		return fmt.Errorf("cannot write clipboard: %w", err)
	}
	if key != tcell.KeyCtrlC {
		cursor.DeleteSelection()
		cursor.ResetSelection()
		v.view.Relocate()
	}
	return nil
}

func (v *editorViewport) paste(text string) error {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if err := validateEditorText(text); err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	cursor := v.view.Cursor
	if cursor.HasSelection() {
		cursor.DeleteSelection()
		cursor.ResetSelection()
	}
	v.view.Buf.Insert(cursor.Loc, text)
	v.view.Relocate()
	return nil
}

func (v *editorViewport) replaceAll(query, replacement string) (int, error) {
	if strings.Contains(query, "\n") || strings.Contains(replacement, "\n") {
		return 0, fmt.Errorf("find and replacement must each fit on one line")
	}
	if err := validateEditorText(query); err != nil {
		return 0, err
	}
	if err := validateEditorText(replacement); err != nil {
		return 0, err
	}
	count, err := v.view.ReplaceAll(query, false, true, replacement)
	if err == nil && count > 0 {
		cursor := v.view.Cursor
		cursor.ResetSelection()
		loc := cursor.Loc
		loc.X = min(loc.X, util.CharacterCount(v.view.Buf.LineBytes(loc.Y)))
		cursor.GotoLoc(loc)
		v.view.Relocate()
		v.updateDirty()
	}
	return count, err
}

func validateEditorText(text string) error {
	if !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\r") {
		return fmt.Errorf("editing requires UTF-8 text with LF or CRLF line endings and no NUL bytes")
	}
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Mark, r) }) {
		return fmt.Errorf("the editor cannot safely edit text containing combining Unicode marks")
	}
	return nil
}
