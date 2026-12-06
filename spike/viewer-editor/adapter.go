// Package spike checks whether the editor can use the commander's UI types.
package spike

import (
	"codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/malivvan/editor"
	"github.com/malivvan/editor/runtime"
)

var (
	_ editor.Screen   = (tcell.Screen)(nil)
	_ cview.Primitive = (*adapter)(nil)
)

type adapter struct {
	*cview.Box
	view *editor.View
}

func newAdapter() *adapter {
	view := editor.NewView(editor.NewBufferFromString("compatibility spike\n", "spike.txt"))
	view.SetRuntimeFiles(runtime.Files)
	view.Blur()
	return &adapter{Box: cview.NewBox(), view: view}
}

func (a *adapter) Draw(screen tcell.Screen) {
	a.view.SetRect(a.GetRect())
	a.view.SetFocus(a.HasFocus())
	a.view.Draw(screen)
}

func (a *adapter) InputHandler() func(*tcell.EventKey, func(cview.Primitive)) {
	return a.WrapInputHandler(func(event *tcell.EventKey, _ func(cview.Primitive)) {
		a.view.HandleEvent(event)
	})
}

func (a *adapter) MouseHandler() func(cview.MouseAction, *tcell.EventMouse, func(cview.Primitive)) (bool, cview.Primitive) {
	return a.WrapMouseHandler(func(_ cview.MouseAction, event *tcell.EventMouse, _ func(cview.Primitive)) (bool, cview.Primitive) {
		return a.view.HandleEvent(event), nil
	})
}
