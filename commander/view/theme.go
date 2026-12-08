package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type Theme struct {
	Content, Metadata, Header, Footer, StatusLine, ColumnHeader          tcell.Style
	ActiveBorder, InactiveBorder, ActiveSelection, InactiveSelection     tcell.Style
	DisabledAction, FocusedAction, EditorGutter, Warning, Error, Success tcell.Style
}

func Graphite(colors int) Theme {
	pick := func(hex int32, reduced tcell.Color) tcell.Color {
		switch {
		case colors == 0:
			return tcell.ColorDefault
		case colors >= 1<<24:
			return tcell.NewHexColor(hex)
		default:
			return reduced
		}
	}
	black := pick(0, tcell.ColorBlack)
	white := pick(0xffffff, tcell.ColorWhite)
	gray := pick(0xaaaaaa, tcell.ColorSilver)
	muted := pick(0x888888, tcell.ColorSilver)
	accent := pick(0x55aaaa, tcell.ColorAqua)
	bar := pick(0x005555, tcell.ColorTeal)
	status := pick(0x151515, tcell.ColorBlack)
	style := tcell.StyleDefault.Foreground(white).Background(black)
	t := Theme{
		Content: style, Metadata: style.Foreground(gray),
		Header: style.Background(bar).Bold(true), Footer: style.Background(bar),
		StatusLine:   style.Foreground(gray).Background(status),
		ColumnHeader: style.Foreground(accent).Bold(true),
		ActiveBorder: style.Foreground(accent), InactiveBorder: style.Foreground(pick(0x777777, tcell.ColorGray)),
		ActiveSelection:   style.Foreground(black).Background(accent),
		InactiveSelection: style.Foreground(black).Background(gray),
		DisabledAction:    style.Foreground(gray).Background(bar),
		FocusedAction:     style.Foreground(black).Background(accent).Bold(true),
		EditorGutter:      style.Foreground(muted).Background(status),
		Warning:           style.Foreground(pick(0xffff55, tcell.ColorYellow)).Bold(true),
		Error:             style.Foreground(pick(0xff5555, tcell.ColorRed)).Bold(true),
		Success:           style.Foreground(pick(0x55ff55, tcell.ColorLime)).Bold(true),
	}
	if colors == 0 {
		t.Header = t.Header.Reverse(true)
		t.ActiveSelection = t.ActiveSelection.Reverse(true).Bold(true)
		t.InactiveSelection = t.InactiveSelection.Underline(true)
		t.FocusedAction = t.FocusedAction.Reverse(true)
		t.DisabledAction = t.DisabledAction.Dim(true)
	}
	return t
}

func (t Theme) StyleButton(b *tview.Button) {
	b.SetLabelColor(t.Footer.GetForeground())
	b.SetBackgroundColor(t.Footer.GetBackground())
	b.SetLabelColorFocused(t.FocusedAction.GetForeground())
	b.SetBackgroundColorFocused(t.FocusedAction.GetBackground())
}

func (t Theme) ApplyDefaults() {
	s := &tview.Styles
	s.PrimitiveBackgroundColor = t.Content.GetBackground()
	s.ContrastPrimaryTextColor = t.Footer.GetForeground()
	s.ContrastBackgroundColor = t.Footer.GetBackground()
	s.MoreContrastBackgroundColor = s.ContrastBackgroundColor
	s.TitleColor = t.Content.GetForeground()
	s.PrimaryTextColor = s.TitleColor
	s.BorderColor = t.ActiveBorder.GetForeground()
	s.GraphicsColor = s.BorderColor
	s.SecondaryTextColor = t.Metadata.GetForeground()
	s.TertiaryTextColor = t.EditorGutter.GetForeground()
	s.InverseTextColor = t.FocusedAction.GetForeground()
	s.ContrastSecondaryTextColor = s.SecondaryTextColor
}

func ThemeFor(app *tview.Application) Theme {
	if screen := app.GetScreen(); screen != nil {
		return Graphite(screen.Colors())
	}
	return Graphite(16)
}

func (t Theme) StyleInput(field *tview.InputField) {
	field.SetLabelColor(t.Metadata.GetForeground())
	field.SetLabelColorFocused(t.ColumnHeader.GetForeground())
	field.SetFieldBackgroundColor(t.StatusLine.GetBackground())
	field.SetFieldBackgroundColorFocused(t.FocusedAction.GetBackground())
	field.SetFieldTextColor(t.Content.GetForeground())
	field.SetFieldTextColorFocused(t.FocusedAction.GetForeground())
}

func (t Theme) StyleList(list *tview.List) {
	list.SetMainTextColor(t.Content.GetForeground())
	list.SetSecondaryTextColor(t.Metadata.GetForeground())
	list.SetSelectedTextColor(t.ActiveSelection.GetForeground())
	list.SetSelectedBackgroundColor(t.ActiveSelection.GetBackground())
	list.SetSelectedTextAttributes(t.ActiveSelection.GetAttributes())
	list.SetHighlightFullLine(true)
	list.SetIndicators("> ", "", "  ", "")
}
