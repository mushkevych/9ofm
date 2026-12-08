package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type Theme struct {
	Content, Metadata, Header, Footer, StatusLine, ColumnHeader          tcell.Style
	ActiveBorder, InactiveBorder, ActiveSelection, InactiveSelection     tcell.Style
	DisabledAction, FocusedAction, EditorGutter, Warning, Error, Success tcell.Style
	ModifiedIndicator                                                    tcell.Style
}

func Graphite(colors int) Theme {
	return graphite(colors, false)
}

func graphite(colors int, plan9VT bool) Theme {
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
	barForeground := white
	barBackground := pick(0x005555, tcell.ColorAqua)
	focusedForeground, focusedBackground := black, accent
	switch {
	case colors == 0:
	case plan9VT:
		// Native vt uses its bright turquoise for ANSI cyan (SGR 46).
		barForeground, barBackground = black, tcell.ColorTeal
		focusedBackground = gray
	case colors < 16:
		// The standard eight-color cyan (#008080) is too dark for black
		// and the palette's ordinary white is too dim for white-on-cyan.
		barForeground, barBackground = black, tcell.ColorSilver
		focusedForeground, focusedBackground = tcell.ColorSilver, tcell.ColorBlack
	case colors < 256:
		barForeground = black
		focusedBackground = white
	case colors < 1<<24:
		barBackground = tcell.NewHexColor(0x005f5f)
	}
	status := pick(0x151515, tcell.ColorBlack)
	style := tcell.StyleDefault.Foreground(white).Background(black)
	bar := style.Foreground(barForeground).Background(barBackground)
	disabled := bar.Dim(true)
	t := Theme{
		Content: style, Metadata: style.Foreground(gray),
		Header: bar.Bold(true), Footer: bar,
		StatusLine:   style.Foreground(gray).Background(status),
		ColumnHeader: style.Foreground(accent).Bold(true),
		ActiveBorder: style.Foreground(accent), InactiveBorder: style.Foreground(pick(0x777777, tcell.ColorGray)),
		ActiveSelection:   style.Foreground(black).Background(accent),
		InactiveSelection: style.Foreground(black).Background(gray),
		DisabledAction:    disabled,
		FocusedAction:     style.Foreground(focusedForeground).Background(focusedBackground).Bold(true),
		EditorGutter:      style.Foreground(muted).Background(status),
		Warning:           style.Foreground(pick(0xffff55, tcell.ColorYellow)).Bold(true),
		Error:             style.Foreground(pick(0xff5555, tcell.ColorRed)).Bold(true),
		Success:           style.Foreground(pick(0x55ff55, tcell.ColorLime)).Bold(true),
	}
	t.ModifiedIndicator = t.Header.Foreground(t.Warning.GetForeground())
	if barForeground == black && colors != 0 {
		t.ModifiedIndicator = t.Warning
	}
	if plan9VT && colors != 0 {
		// SGR bold brightens indexed black in vt, reducing contrast.
		t.Header = t.Header.Bold(false)
		t.FocusedAction = t.FocusedAction.Bold(false)
	}
	if colors == 0 {
		t.Header = t.Header.Reverse(true)
		t.ModifiedIndicator = t.Header
		t.ActiveSelection = t.ActiveSelection.Reverse(true).Bold(true)
		t.InactiveSelection = t.InactiveSelection.Underline(true)
		t.FocusedAction = t.FocusedAction.Reverse(true)
	}
	return t
}

func (t Theme) StyleHeaderButton(b *tview.Button) {
	b.SetLabelColor(t.Header.GetForeground())
	b.SetBackgroundColor(t.Header.GetBackground())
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
		_, nativeVT := screen.(interface{ Plan9VTPalette() })
		return graphite(screen.Colors(), nativeVT)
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
