package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
)

type Action struct {
	Key               tcell.Key
	Label, ShortLabel string
	Enabled           func() bool
	Run               func()
}

func (a Action) enabled() bool {
	return a.Run != nil && (a.Enabled == nil || a.Enabled())
}

type actionSlot struct {
	action   Action
	label    string
	x, width int
}

// ActionBar uses one row. The last action is retained when space is limited.
type ActionBar struct {
	*tview.Box
	Theme      Theme
	actions    []Action
	slots      []actionSlot
	focusedKey tcell.Key
}

func NewActionBar(theme Theme, actions ...Action) *ActionBar {
	bar := &ActionBar{Box: tview.NewBox(), Theme: theme}
	bar.SetActions(actions...)
	return bar
}

func (b *ActionBar) SetActions(actions ...Action) {
	b.actions = append(b.actions[:0], actions...)
	b.layout()
}

func (b *ActionBar) HandleKey(key tcell.Key) bool {
	for _, action := range b.actions {
		if action.Key == key {
			if action.enabled() {
				action.Run()
			}
			return true
		}
	}
	return false
}

func (b *ActionBar) SetRect(x, y, width, height int) {
	b.Box.SetRect(x, y, max(0, width), max(0, height))
	b.layout()
}

func (b *ActionBar) layout() {
	b.slots = b.slots[:0]
	x, _, width, height := b.GetRect()
	if width == 0 || height == 0 || len(b.actions) == 0 {
		return
	}
	total := 0
	for _, action := range b.actions {
		size := displaywidth.String(action.Label)
		total += size
		b.slots = append(b.slots, actionSlot{action: action, label: action.Label, width: size})
	}
	if total > width {
		total = 0
		for i := range b.slots {
			slot := &b.slots[i]
			if slot.action.ShortLabel != "" {
				slot.label = slot.action.ShortLabel
			}
			slot.width = displaywidth.String(slot.label)
			total += slot.width
		}
	}
	for total > width && len(b.slots) > 1 {
		total -= b.slots[len(b.slots)-2].width
		b.slots[len(b.slots)-2] = b.slots[len(b.slots)-1]
		b.slots = b.slots[:len(b.slots)-1]
	}
	if total > width {
		slot := &b.slots[0]
		if slot.action.Key == tcell.KeyF10 && width < 4 {
			slot.label = "×"
		}
		slot.label = displaywidth.TruncateString(slot.label, width, "")
		slot.width = displaywidth.String(slot.label)
		total = slot.width
	}
	extra := width - total
	for i := range b.slots {
		slot := &b.slots[i]
		slot.x = x
		slot.width += extra / len(b.slots)
		if i < extra%len(b.slots) {
			slot.width++
		}
		x += slot.width
	}
}

func (b *ActionBar) Draw(screen tcell.Screen) {
	if !b.GetVisible() {
		return
	}
	x, y, width, height := b.GetRect()
	if height == 0 {
		return
	}
	for col := x; col < x+width; col++ {
		screen.Put(col, y, " ", b.Theme.Footer)
	}
	for _, slot := range b.slots {
		style := b.Theme.Footer
		if !slot.action.enabled() {
			style = b.Theme.DisabledAction
		} else if b.HasFocus() && slot.action.Key == b.focusedKey {
			style = b.Theme.FocusedAction
			if slot.width > displaywidth.String(slot.label)+1 {
				screen.Put(slot.x, y, ">", style)
			}
		}
		start := slot.x + (slot.width-displaywidth.String(slot.label))/2
		screen.PutStrStyled(start, y, slot.label, style)
	}
}

func (b *ActionBar) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return b.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, _ func(tview.Primitive)) (bool, tview.Primitive) {
		x, y := event.Position()
		_, row, _, height := b.GetRect()
		if action != tview.MouseLeftClick || y != row || height == 0 {
			return false, nil
		}
		for _, slot := range b.slots {
			if x >= slot.x && x < slot.x+slot.width && slot.action.enabled() {
				slot.action.Run()
				return true, nil
			}
		}
		return false, nil
	})
}

// ActionRect returns the visible hit area for a key.
func (b *ActionBar) ActionRect(key tcell.Key) (x, y, width, height int) {
	_, y, _, _ = b.GetRect()
	for _, slot := range b.slots {
		if slot.action.Key == key {
			return slot.x, y, slot.width, 1
		}
	}
	return 0, 0, 0, 0
}

// StepFocus moves within the visible enabled actions. A false return lets the
// enclosing layout continue its focus traversal.
func (b *ActionBar) StepFocus(back bool) bool {
	index, step := -1, 1
	if back {
		index, step = len(b.slots), -1
	}
	for i, slot := range b.slots {
		if slot.action.Key == b.focusedKey {
			index = i
			break
		}
	}
	for i := index + step; i >= 0 && i < len(b.slots); i += step {
		if b.slots[i].action.enabled() {
			b.focusedKey = b.slots[i].action.Key
			return true
		}
	}
	return false
}

func (b *ActionBar) Focus(delegate func(tview.Primitive)) {
	b.Box.Focus(delegate)
	if _, _, width, _ := b.ActionRect(b.focusedKey); width == 0 {
		b.StepFocus(false)
	}
}

func (b *ActionBar) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return b.WrapInputHandler(func(event *tcell.EventKey, _ func(tview.Primitive)) {
		if event.Pressed() && tview.HitShortcut(event, tview.Keys.Select, tview.Keys.Select2) {
			if _, _, width, _ := b.ActionRect(b.focusedKey); width > 0 {
				b.HandleKey(b.focusedKey)
			}
		}
	})
}
