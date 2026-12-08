package commander

import (
	"fmt"
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/internal/exportregistry"
)

func TestNamespacePickerActionsAndScrolling(t *testing.T) {
	ui := tview.NewApplication()
	app, err := NewApplication(ui, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)

	explorer := &namespaceExplorer{app: app}
	pane := ui.GetFocus()
	picker := explorer.newPicker()
	explorer.picker = picker
	t.Cleanup(picker.close)
	app.namespaceKey = func(event *tcell.EventKey) bool {
		return explorer.picker != nil && picker.handleKey(event.Key())
	}

	terminal := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 22})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	draw := func(height int) {
		app.pages.SetRect(0, 0, 80, height)
		app.pages.Draw(screen)
	}
	mouse := func(target tview.Primitive, action tview.MouseAction) {
		x, y, w, _ := target.GetRect()
		event := tcell.NewEventMouse(x+w/2, y, tcell.ButtonNone, tcell.ModNone)
		app.pages.MouseHandler()(action, event, ui.SetFocus)
	}
	clickAction := func(key tcell.Key) {
		x, y, w, _ := picker.bar.ActionRect(key)
		if w == 0 {
			t.Fatalf("no slot for %v", key)
		}
		event := tcell.NewEventMouse(x+w/2, y, tcell.ButtonNone, tcell.ModNone)
		app.pages.MouseHandler()(tview.MouseLeftClick, event, ui.SetFocus)
	}
	key := func(value tcell.Key) {
		event := tcell.NewEventKey(value, "", tcell.ModNone)
		if event = ui.GetInputCapture()(event); event != nil {
			ui.GetFocus().InputHandler()(event, ui.SetFocus)
		}
	}

	mainMouse := false
	app.flexLayout.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		mainMouse = true
		return action, event
	})
	draw(18)
	mouse(app.pages, tview.MouseLeftClick)
	if mainMouse || ui.GetFocus() != picker.list.List {
		t.Fatal("click on modal border reached the main page or changed focus")
	}
	mouse(picker.list, tview.MouseScrollDown)
	if row, _ := picker.list.GetOffset(); row != 0 {
		t.Fatalf("empty list offset = %d", row)
	}
	picker.list.AddItem(tview.NewListItem("short"))
	mouse(picker.list, tview.MouseScrollDown)
	if row, _ := picker.list.GetOffset(); row != 0 {
		t.Fatalf("short list offset = %d", row)
	}
	picker.list.Clear()
	var details strings.Builder
	for i := range 200 {
		picker.list.AddItem(tview.NewListItem(fmt.Sprintf("process %d", i)))
		fmt.Fprintf(&details, "line %d\n", i)
	}
	picker.details.SetText(details.String())
	picker.details.ScrollToBeginning()
	draw(18)
	key(tcell.KeyDown)
	if picker.list.GetCurrentItemIndex() != 1 {
		t.Fatal("Down did not move the process selection")
	}
	for range 220 {
		mouse(picker.list, tview.MouseScrollDown)
	}
	draw(18)
	_, _, _, height := picker.list.GetInnerRect()
	if row, _ := picker.list.GetOffset(); row != 200-height || picker.list.GetCurrentItemIndex() != 1 {
		t.Fatalf("list bottom offset = %d, selected = %d", row, picker.list.GetCurrentItemIndex())
	}
	if row, _ := picker.details.GetScrollOffset(); row != 0 {
		t.Fatalf("list wheel moved details to %d", row)
	}
	draw(22)
	_, _, _, height = picker.list.GetInnerRect()
	if row, _ := picker.list.GetOffset(); row != 200-height {
		t.Fatalf("resized list offset = %d", row)
	}
	for range 220 {
		mouse(picker.details, tview.MouseScrollDown)
	}
	draw(22)
	if row, _ := picker.details.GetScrollOffset(); row <= 0 {
		t.Fatal("details did not scroll")
	}
	key(tcell.KeyTab)
	key(tcell.KeyHome)
	draw(22)
	if row, _ := picker.details.GetScrollOffset(); row != 0 {
		t.Fatalf("details Home offset = %d", row)
	}
	key(tcell.KeyBacktab)
	if row, _ := picker.list.GetOffset(); row != 200-height {
		t.Fatalf("moving focus to and from details moved list to %d", row)
	}
	for range 220 {
		mouse(picker.list, tview.MouseScrollUp)
	}
	if row, _ := picker.list.GetOffset(); row != 0 {
		t.Fatalf("list top offset = %d", row)
	}

	raw := "bind -a '#c' /dev\ncd /\n"
	picker.detail = processIdentity{pid: "2"}
	picker.selected = &picker.detail
	picker.detailText = [namespaceViewCount]string{parseNamespaceDescription(raw).topology(), raw}
	picker.showDetailView()
	picker.details.ScrollTo(1, 0)
	key(tcell.KeyCtrlT)
	if picker.detailView != namespaceRawView || picker.details.GetText(false) != raw {
		t.Fatal("Ctrl+T did not expose the original description")
	}
	clickAction(tcell.KeyCtrlT)
	if picker.detailView != namespaceTopologyView || !strings.Contains(picker.details.GetText(false), "bind · after") {
		t.Fatal("the view button did not restore the topology")
	}
	if row, _ := picker.details.GetScrollOffset(); row != 1 {
		t.Fatalf("topology scroll offset = %d, want 1", row)
	}
	if explorer.active != nil || picker.cancelLoad != nil {
		t.Fatal("switching display modes initiated an attachment")
	}

	picker.visible = []namespaceProcess{{processIdentity: processIdentity{pid: "1"}}, {processIdentity: processIdentity{pid: "2"}}}
	picker.selected = &processIdentity{pid: "2"}
	picker.processes = picker.visible
	picker.groups = map[processIdentity]int{picker.visible[0].processIdentity: 1, picker.visible[1].processIdentity: 1}
	picker.grouping = true
	picker.updateProcessList("")
	if len(picker.visible) != 2 || picker.list.GetItemCount() != 2 || picker.list.GetCurrentItemIndex() != 1 {
		t.Fatal("grouping hid a PID or changed selection")
	}
	clickAction(tcell.KeyCtrlG)
	if picker.grouping || len(picker.groups) != 0 || picker.list.GetCurrentItemIndex() != 1 {
		t.Fatal("ungrouping did not retain the selected PID")
	}
	picker.comparing = true
	picker.selected = nil
	picker.detailText[namespaceRawView] = "Current description\nSelected description"
	key(tcell.KeyCtrlT)
	if picker.detailView != namespaceRawView || !strings.Contains(picker.details.GetText(false), "Selected description") {
		t.Fatal("raw comparison requires an attachment selection")
	}
	key(tcell.KeyF4)
	if picker.confirming || picker.cancelLoad != nil || explorer.active != nil {
		t.Fatal("comparison enabled attachment")
	}
	key(tcell.KeyCtrlT)
	picker.comparing = false
	picker.selected = &processIdentity{pid: "2"}
	clickAction(tcell.KeyF4)
	if !picker.confirming || ui.GetFocus() != picker.service {
		t.Fatal("narrow footer Attach did not open the confirmation")
	}
	draw(3)
	key(tcell.KeyF4)
	if !picker.confirming || picker.cancelLoad != nil {
		t.Fatal("shrinking the prompt allowed a hidden confirmation")
	}
	draw(22)
	if ui.GetFocus() != picker.service || !picker.confirming {
		t.Fatal("resizing lost the attachment prompt or focus")
	}
	registered := exportregistry.Record{Endpoint: "/srv/registered", TargetPID: 2, Root: "/registered-root"}
	picker.showExports([]exportregistry.Record{
		registered, {Endpoint: "/srv/other", TargetPID: 99},
	}, nil)
	if item := picker.exports.GetItem(0); !strings.Contains(item.GetSecondaryText(), "PID 2 unverified") {
		t.Fatal("registered PID claim lacks an unverified label")
	}
	key(tcell.KeyTab)
	key(tcell.KeyDown)
	key(tcell.KeyCtrlM)
	if picker.service.GetText() != "" || picker.registration != nil ||
		!strings.Contains(picker.status.GetText(true), "claims PID 99") {
		t.Fatal("an export claiming a different PID was accepted")
	}
	key(tcell.KeyUp)
	key(tcell.KeyCtrlM)
	if picker.service.GetText() != "/srv/registered" || picker.registration == nil || *picker.registration != registered ||
		!picker.confirming || picker.cancelLoad != nil {
		t.Fatal("choosing a registration should only prefill the endpoint")
	}
	picker.service.SetText("/srv/9ofm-test")
	if picker.registration != nil {
		t.Fatal("manual endpoint editing retained the old registration")
	}
	key(tcell.KeyEnter)
	if !picker.confirming || picker.cancelLoad != nil {
		t.Fatal("Enter in the endpoint field submitted the attachment")
	}
	key(tcell.KeyEscape)
	if picker.confirming || explorer.picker == nil {
		t.Fatal("Escape did not dismiss just the attachment prompt")
	}

	key(tcell.KeyF4)
	if !picker.confirming || picker.service.GetText() != "" {
		t.Fatal("opening the prompt retained the previous endpoint")
	}
	key(tcell.KeyEscape)
	key(tcell.KeyF10)
	if name, _ := app.pages.GetFrontPage(); name != namespacePage {
		t.Fatalf("F10 escaped the modal to %s", name)
	}
	clickAction(tcell.KeyCtrlL)
	if !strings.Contains(picker.status.GetText(true), "already active") {
		t.Fatal("narrow footer Local did not dispatch its action")
	}
	clickAction(tcell.KeyEscape)
	if ui.GetFocus() != pane || explorer.active != nil || explorer.picker != nil {
		t.Fatal("exit did not restore pane focus and the original context")
	}
}
