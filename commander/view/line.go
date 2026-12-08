package view

import (
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
)

func SingleLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}

func FitSuffix(text string, width int) string {
	if width <= 0 {
		return ""
	}
	remaining := displaywidth.String(text)
	if remaining <= width {
		return text
	}
	clusters := displaywidth.StringGraphemes(text)
	start := 0
	for remaining > width-1 && clusters.Next() {
		remaining -= clusters.Width()
		start += len(clusters.Value())
	}
	return "…" + text[start:]
}

func DrawLine(screen tcell.Screen, x, y, width int, text string, style tcell.Style) {
	if width <= 0 {
		return
	}
	text = displaywidth.TruncateString(SingleLine(text), width, "…")
	screen.PutStrStyled(x, y, text+strings.Repeat(" ", width-displaywidth.String(text)), style)
}

const SizeWarning = "Terminal too small (minimum 80 × 36)"

func BelowMinimum(width, height int) bool {
	return width < 80 || height < 36
}
