package view

import (
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func TestActionBarLayoutAndInput(t *testing.T) {
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 130, Y: 4})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)

	calls := [3]int{}
	theme := Graphite(16)
	bar := NewActionBar(theme,
		Action{Key: tcell.KeyF2, Label: "F2 日本語é", ShortLabel: "F2 日", Run: func() { calls[0]++ }},
		Action{Key: tcell.KeyF3, Label: "F3 Disabled", ShortLabel: "F3", Run: func() { calls[1]++ }, Enabled: func() bool { return false }},
		Action{Key: tcell.KeyF10, Label: "F10 Exit", ShortLabel: "Exit", Run: func() { calls[2]++ }},
	)
	for _, width := range []int{80, 81, 120, 12, 1, 0} {
		bar.SetRect(2, 1, width, 1)
		x := 2
		for _, slot := range bar.slots {
			if slot.x != x || slot.width < displaywidth.String(slot.label) {
				t.Fatalf("width %d: slot %+v begins before or after %d, or clips", width, slot, x)
			}
			x += slot.width
		}
		if x != 2+width || width > 0 && bar.slots[len(bar.slots)-1].action.Key != tcell.KeyF10 {
			t.Fatalf("width %d: footer coverage or exit placement incorrect", width)
		}
		bar.Draw(screen)
		for col := 2; col < x; col++ {
			_, style, _ := screen.Get(col, 1)
			if style.GetBackground() != theme.Footer.GetBackground() {
				t.Fatalf("width %d: unstyled footer cell %d", width, col)
			}
		}
	}

	bar.SetRect(2, 1, 81, 1)
	click := func(x, y int) bool {
		event := tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone)
		ok, _ := bar.MouseHandler()(tview.MouseLeftClick, event, nil)
		return ok
	}
	if click(1, 1) || click(83, 1) || click(2, 2) || click(bar.slots[1].x, 1) ||
		!click(bar.slots[1].x-1, 1) || !click(82, 1) {
		t.Fatal("incorrect hit testing")
	}
	bar.HandleKey(tcell.KeyF2)
	bar.HandleKey(tcell.KeyF3)
	bar.HandleKey(tcell.KeyF10)
	if calls != [3]int{2, 0, 2} {
		t.Fatalf("activation counts = %v", calls)
	}
}
