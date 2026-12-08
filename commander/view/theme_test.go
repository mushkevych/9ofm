package view

import (
	"fmt"
	"math"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func TestGraphiteCapabilities(t *testing.T) {
	mono := Graphite(0)
	if !mono.ActiveSelection.HasReverse() || !mono.InactiveSelection.HasUnderline() || !mono.DisabledAction.HasDim() {
		t.Fatal("monochrome states must be distinguishable")
	}

	native := graphite(8, true)
	if native.Footer.GetForeground() != tcell.ColorBlack || native.Footer.GetBackground() != tcell.ColorTeal ||
		native.Header.GetForeground() != tcell.ColorBlack || native.Header.HasBold() || native.FocusedAction.HasBold() {
		t.Fatal("native vt bars must use ANSI black without bold brightening")
	}
	rgb := Graphite(1 << 24)
	if rgb.Footer.GetForeground() != tcell.NewHexColor(0xffffff) || rgb.Footer.GetBackground() != tcell.NewHexColor(0x005555) {
		t.Fatal("true color must use Graphite white on dark teal")
	}
}

func TestGraphiteRenderedBarContrast(t *testing.T) {
	for _, colors := range []int{8, 16, 88, 256, 1 << 24} {
		t.Run(fmt.Sprint(colors), func(t *testing.T) {
			term := vt.NewMockTerm(vt.MockOptSize{X: 20, Y: 4})
			screen, err := tcell.NewTerminfoScreenFromTty(term, tcell.OptColors(colors))
			if err != nil {
				t.Fatal(err)
			}
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(screen.Fini)
			theme := Graphite(colors)
			bar := NewActionBar(theme, Action{Key: tcell.KeyF10, Label: "Exit", Run: func() {}})
			bar.SetRect(0, 0, 20, 1)
			bar.Draw(screen)
			DrawLine(screen, 0, 1, 20, "Header", theme.Header)

			// Construct with conflicting colors to exercise the cview override.
			defaults := tview.Styles
			tview.Styles.PrimaryTextColor = tcell.ColorRed
			tview.Styles.MoreContrastBackgroundColor = tcell.ColorGreen
			button := tview.NewButton("Context")
			tview.Styles = defaults
			theme.StyleHeaderButton(button)
			button.SetRect(0, 2, 20, 1)
			button.Draw(screen)
			button.Focus(nil)
			button.SetRect(0, 3, 20, 1)
			button.Draw(screen)
			screen.Show()
			if err := term.Drain(); err != nil {
				t.Fatal(err)
			}
			for _, pos := range []vt.Coord{{X: 8, Y: 0}, {X: 0, Y: 1}, {X: 7, Y: 2}, {X: 7, Y: 3}} {
				cell := term.GetCell(pos)
				if cell.C == "" || cell.C == " " {
					t.Fatalf("no label at %v", pos)
				}
				fg := luminance(cell.S.Fg().RGB())
				bg := luminance(cell.S.Bg().RGB())
				if ratio := (max(fg, bg) + .05) / (min(fg, bg) + .05); ratio < 4.5 {
					t.Fatalf("cell %v: rendered contrast %.2f:1", pos, ratio)
				}
			}
		})
	}
}

func luminance(r, g, b int32) float64 {
	linear := func(c int32) float64 {
		v := float64(c) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	return .2126*linear(r) + .7152*linear(g) + .0722*linear(b)
}
