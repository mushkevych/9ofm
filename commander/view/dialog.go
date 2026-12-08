package view

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

type Dialog struct {
	*tview.Modal
	bounds  [4]int
	text    string
	style   tcell.Style
	warning tcell.Style
	compact bool
}

func NewDialog(theme Theme, style tcell.Style) *Dialog {
	d := &Dialog{Modal: tview.NewModal(), style: style, warning: theme.Warning}
	d.SetBackgroundColor(theme.StatusLine.GetBackground())
	frame, form := d.GetFrame(), d.GetForm()
	frame.SetBorderColor(theme.ActiveBorder.GetForeground())
	frame.SetTitleColor(style.GetForeground())
	form.SetLabelColor(theme.Metadata.GetForeground())
	form.SetLabelColorFocused(theme.ColumnHeader.GetForeground())
	form.SetFieldBackgroundColor(theme.Content.GetBackground())
	form.SetFieldTextColor(theme.Content.GetForeground())
	form.SetFieldBackgroundColorFocused(theme.FocusedAction.GetBackground())
	form.SetFieldTextColorFocused(theme.FocusedAction.GetForeground())
	form.SetButtonBackgroundColor(theme.Footer.GetBackground())
	form.SetButtonTextColor(theme.Footer.GetForeground())
	form.SetButtonBackgroundColorFocused(theme.FocusedAction.GetBackground())
	form.SetButtonTextColorFocused(theme.FocusedAction.GetForeground())
	return d
}

func (d *Dialog) SetText(text string) {
	d.text = text
}

func (d *Dialog) SetTitle(title string) {
	d.GetFrame().SetTitle(title)
}

func (d *Dialog) SetRect(x, y, width, height int) {
	d.bounds = [4]int{x, y, width, height}
	d.Modal.SetRect(x, y, width, height)
}

func (d *Dialog) Draw(screen tcell.Screen) {
	if !d.GetVisible() {
		return
	}
	x, y, availableWidth, availableHeight := d.bounds[0], d.bounds[1], d.bounds[2], d.bounds[3]
	screenWidth, screenHeight := screen.Size()
	availableWidth = min(availableWidth, screenWidth-x)
	availableHeight = min(availableHeight, screenHeight-y)
	form := d.GetForm()
	buttonsWidth := 0
	for i := range form.GetButtonCount() {
		buttonsWidth += tview.TaggedStringWidth(form.GetButton(i).GetLabel()) + 5
	}
	minWidth := max(16, buttonsWidth+4)
	for i := range form.GetFormItemCount() {
		minWidth = max(minWidth, tview.TaggedStringWidth(form.GetFormItem(i).GetLabel())+9)
	}
	formHeight := form.GetFormItemCount()*2 + 6
	d.compact = availableWidth < minWidth || availableHeight < formHeight+1
	if d.compact {
		screen.HideCursor()
		if availableHeight > 0 {
			DrawLine(screen, x, y+availableHeight/2, availableWidth, "Resize to continue · Esc cancels", d.warning)
		}
		return
	}

	width := min(availableWidth, max(48, availableWidth/2, minWidth))
	lines := tview.WordWrap(d.text, width-4)
	frame := d.GetFrame()
	frame.Clear()
	maxLines := availableHeight - formHeight
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = "…"
	}
	for _, line := range lines {
		frame.AddText(line, true, tview.AlignLeft, d.style.GetForeground())
	}
	height := len(lines) + formHeight
	x += (availableWidth - width) / 2
	y += (availableHeight - height) / 2
	d.Modal.SetRect(x, y, width, height)
	frame.SetRect(x, y, width, height)
	frame.Draw(screen)
}

// BlocksInput keeps hidden controls inactive while leaving cancellation to the caller.
func (d *Dialog) BlocksInput(key tcell.Key) bool {
	return d.compact && key != tcell.KeyEscape && key != tcell.KeyCtrlC
}

func (d *Dialog) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if d.compact {
			return true, nil
		}
		_, capture := d.Modal.MouseHandler()(action, event, focus)
		return true, capture
	}
}
