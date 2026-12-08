package view

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestGraphiteCapabilities(t *testing.T) {
	mono, basic, rgb := Graphite(0), Graphite(16), Graphite(1<<24)
	if !mono.ActiveSelection.HasReverse() || !mono.InactiveSelection.HasUnderline() || !mono.DisabledAction.HasDim() {
		t.Fatal("monochrome states must be distinguishable")
	}
	if basic.Footer.GetBackground() != tcell.ColorTeal ||
		basic.ActiveSelection.GetBackground() != tcell.ColorAqua {
		t.Fatal("expected indexed Graphite colors")
	}
	if rgb.Footer.GetBackground() != tcell.NewHexColor(0x005555) ||
		rgb.Footer.GetForeground() == rgb.DisabledAction.GetForeground() {
		t.Fatal("expected RGB Graphite and a distinct disabled color")
	}
}
