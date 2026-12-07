package commander

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
)

type namespaceProcess struct {
	pid  string
	name string
}

func listNamespaceProcesses(ctx context.Context) ([]namespaceProcess, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	processes := make([]namespaceProcess, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid := entry.Name()
		if _, err := strconv.ParseUint(pid, 10, 32); err != nil || !entry.IsDir() {
			continue
		}
		status, err := os.ReadFile("/proc/" + pid + "/status")
		if err != nil && os.IsNotExist(err) {
			continue
		}
		// proc(3) reserves the first 27 bytes of status for the process name.
		name := strings.TrimSpace(string(status[:min(len(status), 27)]))
		processes = append(processes, namespaceProcess{pid, name})
	}
	return processes, nil
}

type namespaceExplorer struct {
	app       *Application
	header    *tview.Button
	picker    *namespacePicker
	active    *namespaceExport
	local     [2]string
	readError error
}

type namespacePicker struct {
	explorer   *namespaceExplorer
	list       *namespaceProcessList
	processes  []namespaceProcess
	details    *tview.TextView
	service    *tview.InputField
	actions    []*tview.Button
	confirming bool
	status     *tview.TextView
	previous   tview.Primitive
	selected   *processIdentity
	ctx        context.Context
	close      context.CancelFunc
	cancelRead context.CancelFunc
	cancelLoad context.CancelFunc
}

type processIdentity struct {
	pid  string
	info os.FileInfo
}

func (p processIdentity) validate() error {
	current, err := os.Stat("/proc/" + p.pid)
	if err != nil {
		return fmt.Errorf("verify PID %s: %w", p.pid, err)
	}
	if !os.SameFile(p.info, current) || p.info.Sys().(*syscall.Dir).Qid != current.Sys().(*syscall.Dir).Qid {
		return fmt.Errorf("PID %s now belongs to a different process", p.pid)
	}
	return nil
}

func (app *Application) addNamespaceHeader() {
	explorer := &namespaceExplorer{app: app}
	explorer.header = tview.NewButton("Namespace: current  [Ctrl+N]")
	open := func() {
		if explorer.picker == nil {
			explorer.picker = explorer.openPicker()
		}
	}
	explorer.header.SetSelectedFunc(open)
	app.flexLayout.AddItem(explorer.header, 1, 1, false)
	app.closeNamespace = func() {
		if explorer.picker != nil {
			explorer.picker.close()
		}
		if explorer.active != nil {
			explorer.active.Close()
		}
	}
	app.namespaceKey = func(event *tcell.EventKey) bool {
		if picker := explorer.picker; picker != nil {
			return picker.handleKey(event.Key())
		}
		if event.Key() == tcell.KeyCtrlN {
			focus := app.tviewApp.GetFocus()
			if focus == app.AlphaPanel.GraphicElement() || focus == app.BetaPanel.GraphicElement() {
				open()
				return true
			}
		}
		return false
	}
}

func (e *namespaceExplorer) closePicker() {
	picker := e.picker
	picker.close()
	e.picker = nil
	e.app.pages.ShowPage(mainPage)
	e.app.pages.RemovePage(namespacePage)
	e.app.tviewApp.SetFocus(picker.previous)
}

func (p *namespacePicker) moveFocus(back bool) {
	fields := []tview.Primitive{p.list.List, p.details}
	if p.confirming {
		fields = append(fields, p.service)
	}
	for _, button := range p.actions {
		fields = append(fields, button)
	}
	for i, field := range fields {
		if field == p.explorer.app.tviewApp.GetFocus() {
			step := 1
			if back {
				step = len(fields) - 1
			}
			p.explorer.app.tviewApp.SetFocus(fields[(i+step)%len(fields)])
			return
		}
	}
}

func (p *namespacePicker) handleKey(key tcell.Key) bool {
	switch key {
	case tcell.KeyTab, tcell.KeyBacktab:
		p.moveFocus(key == tcell.KeyBacktab)
	case tcell.KeyEnter, tcell.KeyCtrlM, tcell.KeyCtrlJ:
		if p.list.HasFocus() {
			p.runAction(tcell.KeyF3)
		} else {
			return p.service.HasFocus()
		}
	case tcell.KeyCtrlC, tcell.KeyCtrlN:
		return true
	case tcell.KeyF2, tcell.KeyF3, tcell.KeyF4, tcell.KeyF5, tcell.KeyF6, tcell.KeyF7, tcell.KeyCtrlL, tcell.KeyEscape:
		p.runAction(key)
	default:
		return false
	}
	return true
}

func (p *namespacePicker) runAction(key tcell.Key) {
	switch key {
	case tcell.KeyF3:
		p.inspectSelected(p.list.GetCurrentItemIndex())
	case tcell.KeyF4:
		p.attachAction()
	case tcell.KeyCtrlL:
		p.dismissAttach()
		p.returnLocal()
	case tcell.KeyEscape:
		if p.confirming {
			p.dismissAttach()
			p.status.SetText("Attachment canceled.")
			return
		}
		p.explorer.closePicker()
	case tcell.KeyF2, tcell.KeyF5, tcell.KeyF6, tcell.KeyF7:
		p.status.SetText("This action is unavailable in this version.")
	}
}

func (e *namespaceExplorer) newPicker() *namespacePicker {
	app := e.app
	ctx, cancel := context.WithCancel(context.Background())
	picker := &namespacePicker{
		explorer: e, previous: app.tviewApp.GetFocus(), ctx: ctx, close: cancel,
		list: &namespaceProcessList{tview.NewList()}, details: tview.NewTextView(),
	}
	picker.list.ShowSecondaryText(false)
	picker.list.SetSelectedAlwaysVisible(false)
	picker.list.SetBorder(true)
	picker.list.SetTitle("Processes")
	picker.details.SetBorder(true)
	picker.details.SetTitle("Namespace")
	picker.details.SetDynamicColors(false)
	picker.details.SetScrollable(true)
	picker.details.SetText("Loading processes…")

	picker.service = tview.NewInputField()
	picker.service.SetLabel("Read-only export ")
	picker.service.SetPlaceholder("/srv/name")
	picker.service.SetVisible(false)
	picker.service.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if !picker.confirming {
			return action, nil
		}
		return action, event
	})
	picker.status = tview.NewTextView()
	if e.readError != nil {
		picker.status.SetText(e.readError.Error())
	}

	body := tview.NewFlex()
	body.AddItem(picker.list, 0, 1, true)
	body.AddItem(picker.details, 0, 2, false)
	page := tview.NewFlex()
	page.SetDirection(tview.FlexRow)
	page.SetBorder(true)
	page.SetTitle("Context Viewer")
	page.AddItem(body, 0, 1, true)
	page.AddItem(picker.service, 1, 0, false)
	page.AddItem(picker.status, 2, 0, false)
	for _, row := range [][]struct {
		key   tcell.Key
		label string
	}{
		{{tcell.KeyF3, "F3 View"}, {tcell.KeyF4, "F4 Attach"}},
		{{tcell.KeyCtrlL, "Ctrl+L Local"}, {tcell.KeyEscape, "Esc Exit"}},
	} {
		footer := tview.NewFlex()
		for _, action := range row {
			button := tview.NewButton(action.label)
			button.SetSelectedFunc(func() { picker.runAction(action.key) })
			picker.actions = append(picker.actions, button)
			footer.AddItem(button, 0, 1, false)
		}
		page.AddItem(footer, 1, 0, false)
	}
	unavailable := tview.NewTextView()
	unavailable.SetText("Unavailable in this version\nF2 Filter · F5 Refresh\nF6 Compare · F7 Reconstruct")
	for _, label := range []*tview.TextView{picker.status, unavailable} {
		label.SetScrollable(false)
		label.SetMouseCapture(func(action tview.MouseAction, _ *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
			return action, nil
		})
	}
	page.AddItem(unavailable, 3, 0, false)
	app.pages.HidePage(mainPage)
	app.pages.AddPage(namespacePage, page, true, true)
	app.tviewApp.SetFocus(picker.list.List)
	return picker
}

type namespaceProcessList struct {
	*tview.List
}

func (l *namespaceProcessList) Draw(screen tcell.Screen) {
	// With selection-following disabled, cview leaves the offset unclamped on resize.
	row, column := l.GetOffset()
	_, _, _, height := l.GetInnerRect()
	l.SetOffset(min(row, max(0, l.GetItemCount()-max(1, height))), column)
	l.List.Draw(screen)
}

func (e *namespaceExplorer) openPicker() *namespacePicker {
	picker := e.newPicker()
	ctx := picker.ctx

	go func() {
		processes, err := listNamespaceProcesses(ctx)
		picker.update(ctx, func() {
			switch {
			case err != nil:
				picker.details.SetText(fmt.Sprintf("Cannot list processes: %v", err))
			case len(processes) == 0:
				picker.details.SetText("No processes visible in /proc.")
			default:
				picker.processes = processes
				picker.details.SetText("Select a process to inspect its namespace.")
				for _, process := range processes {
					label := strings.TrimSpace(process.pid + "  " + process.name)
					picker.list.AddItem(tview.NewListItem(tview.Escape(label)))
				}
			}
		})
	}()
	return picker
}

func (p *namespacePicker) inspectSelected(index int) {
	if index < 0 || index >= len(p.processes) {
		return
	}
	p.dismissAttach()
	pid := p.processes[index].pid
	if p.cancelRead != nil {
		p.cancelRead()
	}
	p.stopLoad()
	p.selected = nil
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelRead = cancel
	p.status.SetText("")
	p.details.SetTitle("Namespace of PID " + pid)
	p.details.SetText("Reading namespace for PID " + pid + "…")
	p.details.ScrollToBeginning()
	go func() {
		process, data, err := inspectNamespaceProcess(pid)
		p.update(ctx, func() {
			if err != nil {
				p.details.SetText(fmt.Sprintf("Cannot read namespace for PID %s: %v", pid, err))
				return
			}
			p.selected = &process
			p.details.SetText(string(data))
			p.details.ScrollToBeginning()
			p.status.SetText("F4 to attach an operator-associated export for PID " + pid + ".")
		})
	}()
}

func inspectNamespaceProcess(pid string) (processIdentity, []byte, error) {
	process := processIdentity{pid: pid}
	proc := "/proc/" + pid
	info, err := os.Stat(proc)
	if err != nil {
		return process, nil, err
	}
	process.info = info
	data, err := os.ReadFile(proc + "/ns")
	if err == nil {
		err = process.validate()
	}
	return process, data, err
}

func (p *namespacePicker) stopLoad() {
	if p.cancelLoad != nil {
		p.cancelLoad()
	}
}

func (p *namespacePicker) dismissAttach() {
	if p.confirming {
		p.confirming = false
		p.service.SetVisible(false)
		p.actions[1].SetLabel("F4 Attach")
		p.explorer.app.tviewApp.SetFocus(p.list.List)
	}
}

func (p *namespacePicker) attachAction() {
	index := p.list.GetCurrentItemIndex()
	if p.selected == nil || index < 0 || index >= len(p.processes) || p.selected.pid != p.processes[index].pid {
		p.status.SetText("Inspect a process before attaching its export.")
		return
	}
	if !p.confirming {
		p.confirming = true
		p.service.SetText("")
		p.service.SetVisible(true)
		p.actions[1].SetLabel("F4 Confirm")
		p.status.SetText("PID " + p.selected.pid + " · F4 confirms attachment.")
		p.explorer.app.tviewApp.SetFocus(p.service)
		return
	}
	service := strings.TrimSpace(p.service.GetText())
	if !exportServicePath(service) {
		p.status.SetText("Enter a read-only service path of the form /srv/name.")
		return
	}
	p.dismissAttach()
	p.stopLoad()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelLoad = cancel
	process := *p.selected
	p.status.SetText("Opening " + service + "…")
	go p.openExport(ctx, process, service)
}

func (p *namespacePicker) openExport(ctx context.Context, process processIdentity, service string) {
	if err := process.validate(); err != nil {
		p.showError(ctx, err)
		return
	}
	export, err := startNamespaceExport(service)
	if err != nil {
		p.showError(ctx, err)
		return
	}
	stop := context.AfterFunc(ctx, export.Close)
	_, err = export.receive()
	if err != nil {
		stop()
		export.Close()
		p.showError(ctx, err)
		return
	}
	filesystem := model.NewReadOnlyDirectorySession(export)
	views, err := loadPaneViews(filesystem, "/", "/")
	if err == nil {
		err = process.validate()
	}
	if err != nil {
		stop()
		export.Close()
		p.showError(ctx, err)
		return
	}
	p.update(ctx, func() {
		if !stop() {
			return
		}
		e := p.explorer
		old := e.active
		if old == nil {
			e.local = [2]string{e.app.AlphaPanel.GetPwd(), e.app.BetaPanel.GetPwd()}
		}
		e.active, e.readError = export, nil
		header := "Namespace: PID " + process.pid + " (read-only)"
		e.header.SetLabel(header + "  [Ctrl+N]")
		export.onFailure = func(err error) {
			e.readError = err
			e.header.SetLabel(header + " — read error  [Ctrl+N]")
		}
		e.app.installFilesystem(filesystem, views)
		e.closePicker()
		if old != nil {
			go old.Close()
		}
	})
}

func (p *namespacePicker) returnLocal() {
	e := p.explorer
	if e.active == nil {
		p.status.SetText("The local namespace is already active.")
		return
	}
	p.stopLoad()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelLoad = cancel
	paths := e.local
	p.status.SetText("Returning to the local namespace…")
	go func() {
		local := model.NewLocalFilesystemSession()
		views, err := loadPaneViews(local, paths[0], paths[1])
		if err != nil {
			p.showError(ctx, err)
			return
		}
		p.update(ctx, func() {
			old := e.active
			e.active, e.readError = nil, nil
			e.app.installFilesystem(local, views)
			e.header.SetLabel("Namespace: current  [Ctrl+N]")
			e.closePicker()
			go old.Close()
		})
	}()
}

func (p *namespacePicker) showError(ctx context.Context, err error) {
	p.update(ctx, func() { p.status.SetText(err.Error()) })
}

func (p *namespacePicker) update(ctx context.Context, apply func()) {
	if ctx.Err() == nil {
		p.explorer.app.tviewApp.QueueUpdateDraw(func() {
			if ctx.Err() == nil {
				apply()
			}
		})
	}
}
