package commander

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/internal/exportregistry"
)

type namespaceExplorer struct {
	app            *Application
	header         *tview.Button
	picker         *namespacePicker
	active         *namespaceExport
	local          [2]string
	history        map[string]namespaceHistoryEntry
	activeService  exportregistry.Service
	activeEndpoint string
	activePID      string
	activeRoot     string
	fallback       string
	readError      error
	activeDetail   string
	retiring       sync.WaitGroup
}

const (
	namespaceTopologyView = iota
	namespaceRawView
	namespaceViewCount
)

type namespacePicker struct {
	explorer        *namespaceExplorer
	list            *namespaceProcessList
	processes       []namespaceProcess
	visible         []namespaceProcess
	cursor          processIdentity
	prompt          bool
	filter          *tview.InputField
	count           *tview.TextView
	scanning        bool
	cancelScan      context.CancelFunc
	detail          processIdentity
	details         *tview.TextView
	grouping        bool
	groupScan       bool
	groups          map[processIdentity]int
	cancelGroups    context.CancelFunc
	comparing       bool
	detailView      int
	detailText      [namespaceViewCount]string
	detailScroll    [namespaceViewCount][2]int
	body            *tview.Flex
	exports         *tview.List
	cancelDiscovery context.CancelFunc
	service         *tview.InputField
	registration    *exportregistry.Record
	bar             *view.ActionBar
	page            *namespaceLayout
	confirming      bool
	status          *tview.TextView
	previous        tview.Primitive
	selected        *processIdentity
	ctx             context.Context
	close           context.CancelFunc
	cancelRead      context.CancelFunc
	cancelLoad      context.CancelFunc
}

func (app *Application) addNamespaceHeader() {
	explorer := &namespaceExplorer{app: app, history: make(map[string]namespaceHistoryEntry)}
	explorer.header = tview.NewButton("")
	explorer.updateHeader()
	open := func() {
		if explorer.picker == nil {
			explorer.picker = explorer.openPicker()
		}
	}
	explorer.header.SetSelectedFunc(open)
	app.theme.StyleHeaderButton(explorer.header)
	app.flexLayout.AddItem(explorer.header, 1, 0, false)
	app.closeNamespace = func(searchDone <-chan struct{}) {
		if explorer.picker != nil {
			explorer.picker.close()
		}
		explorer.retire(explorer.active, searchDone)
		explorer.retiring.Wait()
	}
	app.namespaceKey = func(event *tcell.EventKey) bool {
		if picker := explorer.picker; picker != nil {
			return picker.handleKey(event.Key())
		}
		if event.Key() == tcell.KeyCtrlN {
			focus := app.tviewApp.GetFocus()
			if focus == app.AlphaPanel.GraphicElement() || focus == app.BetaPanel.GraphicElement() ||
				focus == explorer.header {
				open()
				return true
			}
		}
		return false
	}
}

func (e *namespaceExplorer) retire(export *namespaceExport, searchDone <-chan struct{}) {
	if export == nil {
		return
	}
	if searchDone == nil {
		export.Close()
	}
	e.retiring.Go(func() {
		if searchDone != nil {
			<-searchDone
			export.Close()
		}
		select {
		case <-export.done:
		case <-time.After(exportTimeout):
		}
	})
}

func (e *namespaceExplorer) updateHeader() {
	if e.active == nil {
		e.header.SetLabel("9ofm | Current namespace: Local  [Ctrl+N]")
		return
	}
	label := "9P · PID " + e.activePID + " unverified · read-only"
	if e.readError != nil {
		label = "9P unavailable · PID " + e.activePID + " unverified"
	}
	root := "Root /"
	if e.activeRoot != "" {
		root = "Claimed root " + e.activeRoot
	}
	root += " · " + e.activeEndpoint
	if e.fallback != "" {
		root = e.fallback + " · " + root
	}
	e.header.SetLabel("9ofm | Ctrl+N Context | " + label + " | " + tview.Escape(view.SingleLine(root)))
}

func (e *namespaceExplorer) rememberPaths() {
	paths := [2]string{e.app.AlphaPanel.GetPwd(), e.app.BetaPanel.GetPwd()}
	if e.active == nil {
		e.local = paths
		return
	}
	e.history[e.activeEndpoint] = namespaceHistoryEntry{service: e.activeService, paths: paths}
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
	fields := []tview.Primitive{p.list.List, p.filter}
	if p.confirming {
		fields = append(fields, p.service, p.exports)
	} else {
		fields = []tview.Primitive{p.list.List, p.details, p.filter}
	}
	fields = append(fields, p.bar)
	if p.bar.HasFocus() && p.bar.StepFocus(back) {
		return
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
	if p.page.compact() && key != tcell.KeyEscape {
		return true
	}
	switch key {
	case tcell.KeyTab, tcell.KeyBacktab:
		p.moveFocus(key == tcell.KeyBacktab)
	case tcell.KeyEnter, tcell.KeyCtrlM, tcell.KeyCtrlJ:
		if p.list.HasFocus() {
			p.runAction(tcell.KeyF3)
		} else if p.filter.HasFocus() {
			p.explorer.app.tviewApp.SetFocus(p.list.List)
		} else if p.confirming && p.exports.HasFocus() {
			p.chooseExport(p.exports.GetCurrentItem())
		} else {
			return p.service.HasFocus()
		}
	case tcell.KeyCtrlC, tcell.KeyCtrlN:
		return true
	case tcell.KeyF7:
		p.runAction(key)
	default:
		return p.bar.HandleKey(key)
	}
	return true
}

func (p *namespacePicker) runAction(key tcell.Key) {
	switch key {
	case tcell.KeyF2:
		p.dismissAttach()
		p.explorer.app.tviewApp.SetFocus(p.filter)
	case tcell.KeyF3:
		p.inspectSelected(false, false)
	case tcell.KeyF5:
		p.refresh(true)
	case tcell.KeyF6:
		p.inspectSelected(false, true)
	case tcell.KeyF4:
		p.attachAction()
	case tcell.KeyCtrlG:
		p.toggleGroups()
	case tcell.KeyCtrlT:
		p.toggleDetailView()
	case tcell.KeyCtrlL:
		p.dismissAttach()
		p.returnLocal()
	case tcell.KeyEscape:
		if p.confirming {
			p.dismissAttach()
			p.setStatus("Attachment canceled.", p.explorer.app.theme.StatusLine)
			return
		}
		p.explorer.closePicker()
	case tcell.KeyF7:
		p.setStatus("This action is unavailable in this version.", p.explorer.app.theme.Warning)
	}
}

func (e *namespaceExplorer) newPicker() *namespacePicker {
	app := e.app
	ctx, cancel := context.WithCancel(context.Background())
	previous := app.tviewApp.GetFocus()
	if previous == e.header {
		previous = app.activeFilePanel.GraphicElement()
	}
	picker := &namespacePicker{
		explorer: e, previous: previous, ctx: ctx, close: cancel,
		list: &namespaceProcessList{tview.NewList()}, details: tview.NewTextView(),
	}
	picker.list.ShowSecondaryText(false)
	picker.list.SetSelectedAlwaysVisible(false)
	app.theme.StyleList(picker.list.List)
	picker.list.SetBorder(true)
	picker.list.SetTitle("Processes")
	picker.details.SetBorder(true)
	picker.details.SetTitle("Namespace")
	picker.details.SetDynamicColors(false)
	picker.details.SetScrollable(true)
	picker.details.SetText("Loading processes…")

	picker.filter = tview.NewInputField()
	app.theme.StyleInput(picker.filter)
	picker.filter.SetLabel("Filter ")
	picker.filter.SetPlaceholder("PID, name or user")
	picker.filter.SetChangedFunc(func(query string) { picker.updateProcessList(query) })
	picker.count = tview.NewTextView()

	picker.service = tview.NewInputField()
	app.theme.StyleInput(picker.service)
	picker.service.SetLabel("Read-only export ")
	picker.service.SetPlaceholder("/srv/name")
	picker.service.SetChangedFunc(func(string) { picker.registration = nil })
	picker.service.SetVisible(false)
	picker.service.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if !picker.confirming {
			return action, nil
		}
		return action, event
	})
	picker.status = tview.NewTextView()
	picker.status.SetBackgroundColor(app.theme.StatusLine.GetBackground())
	if e.readError != nil {
		picker.setStatus("Connection error: "+e.readError.Error(), app.theme.Error)
	} else if e.active != nil {
		picker.setStatus(e.activeDetail, app.theme.StatusLine)
	}

	picker.exports = tview.NewList()
	app.theme.StyleList(picker.exports)
	picker.exports.SetBorder(true)
	picker.exports.SetTitle("Exports · Enter to choose")
	picker.exports.SetSelectedFunc(func(_ int, item *tview.ListItem) { picker.chooseExport(item) })
	picker.body = tview.NewFlex()
	picker.body.AddItem(picker.list, 0, 1, true)
	picker.body.AddItem(picker.details, 0, 2, false)
	picker.bar = view.NewActionBar(app.theme)
	picker.updateActions()
	page := &namespaceLayout{Flex: tview.NewFlex(), theme: app.theme}
	picker.page = page
	page.SetDirection(tview.FlexRow)
	page.SetBorder(true)
	page.SetTitle("Context Viewer | Read-only exports")
	page.AddItem(picker.filter, 1, 0, false)
	page.AddItem(picker.count, 1, 0, false)
	page.AddItem(picker.body, 0, 1, true)
	page.AddItem(picker.service, 1, 0, false)
	page.AddItem(picker.status, 2, 0, false)
	page.AddItem(picker.bar, 1, 0, false)
	for _, label := range []*tview.TextView{picker.status, picker.count} {
		label.SetScrollable(false)
		label.SetMouseCapture(ignoreNamespaceMouse)
	}
	app.pages.HidePage(mainPage)
	app.pages.AddPage(namespacePage, page, true, true)
	app.tviewApp.SetFocus(picker.list.List)
	return picker
}

func ignoreNamespaceMouse(action tview.MouseAction, _ *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
	return action, nil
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
	picker.refresh(false)
	return picker
}

func (p *namespacePicker) currentProcess() (namespaceProcess, bool) {
	index := p.list.GetCurrentItemIndex()
	if p.prompt {
		index--
	}
	if index < 0 || index >= len(p.visible) {
		return namespaceProcess{}, false
	}
	return p.visible[index], true
}

func (p *namespacePicker) refresh(inspect bool) {
	if p.cancelScan != nil {
		p.cancelScan()
	}
	p.dismissAttach()
	p.stopLoad()
	p.stopRead()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelScan = cancel
	p.scanning = true
	if p.cancelGroups != nil {
		p.cancelGroups()
	}
	p.groupScan = false
	p.updateProcessCount()
	go func() {
		processes, err := listNamespaceProcesses(ctx)
		p.update(ctx, func() {
			p.scanning = false
			if err != nil {
				p.refreshGroups()
				p.setStatus(fmt.Sprintf("Cannot list processes: %v", err), p.explorer.app.theme.Error)
				return
			}
			p.processes = processes
			if p.explorer.active != nil && p.explorer.readError == nil {
				p.setStatus(p.explorer.activeDetail, p.explorer.app.theme.StatusLine)
			}
			p.refreshGroups()
			if inspect {
				p.inspectSelected(true, p.comparing)
			}
		})
	}()
}

func (p *namespacePicker) updateProcessCount() {
	if p.scanning {
		p.count.SetText(fmt.Sprintf("Loading… %d of %d", len(p.visible), len(p.processes)))
		return
	}
	switch {
	case p.groupScan:
		p.count.SetText(fmt.Sprintf("Grouping… %d of %d", len(p.visible), len(p.processes)))
	case p.grouping:
		p.count.SetText(fmt.Sprintf("%d/%d · Similar groups", len(p.visible), len(p.processes)))
	default:
		p.count.SetText(fmt.Sprintf("%d of %d processes", len(p.visible), len(p.processes)))
	}
}

func (p *namespacePicker) updateProcessList(query string) {
	if current, ok := p.currentProcess(); ok {
		p.cursor = current.processIdentity
	}
	row, column := p.list.GetOffset()
	_, _, _, height := p.list.GetInnerRect()
	previous := p.list.GetCurrentItemIndex()
	wasVisible := previous >= row && previous < row+height
	p.visible = filterNamespaceProcesses(p.processes, query)
	if len(p.groups) > 0 {
		p.visible = slices.Clone(p.visible)
		slices.SortStableFunc(p.visible, func(a, b namespaceProcess) int {
			groupA, groupB := p.groups[a.processIdentity], p.groups[b.processIdentity]
			if groupA == 0 || groupB == 0 {
				return cmp.Compare(groupB, groupA)
			}
			return cmp.Compare(groupA, groupB)
		})
	}
	title := "Processes"
	if p.grouping {
		title = "Similar descriptions"
	}
	p.list.SetTitle(title)
	index := slices.IndexFunc(p.visible, func(process namespaceProcess) bool {
		return p.cursor == process.processIdentity
	})
	p.prompt = index < 0 && p.cursor.pid != "" && len(p.visible) > 0
	p.list.Clear()
	if p.prompt {
		p.list.AddItem(tview.NewListItem("Select a process"))
	}
	for _, process := range p.visible {
		label := strings.TrimSpace(process.label())
		if group := p.groups[process.processIdentity]; group != 0 {
			label = fmt.Sprintf("G%d %s", group, label)
		}
		p.list.AddItem(tview.NewListItem(tview.Escape(label)))
	}
	p.list.SetCurrentItem(max(0, index))
	if index >= 0 {
		if wasVisible {
			row = min(index, max(row, index-height+1))
		}
		p.list.SetOffset(row, column)
	}
	p.updateProcessCount()
	if current, ok := p.currentProcess(); ok && p.detail == current.processIdentity {
		return
	}
	p.stopRead()
	p.stopLoad()
	p.dismissAttach()
	p.selected = nil
	if p.detail.pid != "" {
		p.setStatus("", p.explorer.app.theme.StatusLine)
	}
	p.detail = processIdentity{}
	p.resetDetailViews()
	p.details.SetTitle("Namespace")
	switch {
	case len(p.processes) == 0:
		p.details.SetText("No processes visible in /proc.")
	case len(p.visible) == 0:
		p.details.SetText("No processes match the filter.")
	case p.prompt:
		p.details.SetText("Previous process unavailable in this list. Choose a process.")
	default:
		p.details.SetText("Select a process to inspect its namespace.")
	}
	p.details.ScrollToBeginning()
}

func (p *namespacePicker) stopRead() {
	if p.cancelRead != nil {
		p.cancelRead()
	}
}

func (p *namespacePicker) inspectSelected(preserveScroll, compare bool) {
	process, ok := p.currentProcess()
	if !ok || p.scanning {
		if compare && !p.scanning {
			p.setStatus("Select a process to compare.", p.explorer.app.theme.StatusLine)
		}
		return
	}
	p.dismissAttach()
	p.stopRead()
	p.stopLoad()
	p.selected = nil
	preserveScroll = preserveScroll && p.detail == process.processIdentity && p.comparing == compare
	p.detail = process.processIdentity
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelRead = cancel
	p.setStatus("Reading namespace for PID "+process.pid+"…", p.explorer.app.theme.StatusLine)
	if !preserveScroll {
		p.resetDetailViews()
		p.details.SetTitle("Namespace of PID " + process.pid)
		p.details.SetText("")
		p.details.ScrollToBeginning()
	}
	p.comparing = compare
	go func() {
		views, err := readNamespaceViews(ctx, process.processIdentity, compare)
		p.update(ctx, func() {
			if err != nil {
				p.resetDetailViews()
				p.setStatus("", p.explorer.app.theme.StatusLine)
				p.details.SetTitle("Namespace of PID " + process.pid)
				p.details.SetText(fmt.Sprintf("Cannot read namespace for PID %s: %v", process.pid, err))
				p.details.ScrollToBeginning()
				return
			}
			if preserveScroll {
				p.saveDetailScroll()
			}
			p.detailText = views
			p.showDetailView()
			if compare {
				p.setStatus("", p.explorer.app.theme.StatusLine)
				return
			}
			p.selected = &process.processIdentity
			p.setStatus("F4 to attach an operator-associated export for PID "+process.pid+".", p.explorer.app.theme.StatusLine)
		})
	}()
}

func (p *namespacePicker) resetDetailViews() {
	p.comparing = false
	p.detailView = namespaceTopologyView
	p.detailText = [namespaceViewCount]string{}
	p.detailScroll = [namespaceViewCount][2]int{}
	p.updateActions()
}

func (p *namespacePicker) saveDetailScroll() {
	row, column := p.details.GetScrollOffset()
	p.detailScroll[p.detailView] = [2]int{row, column}
}

func (p *namespacePicker) toggleDetailView() {
	if p.detailText[namespaceTopologyView] == "" {
		p.setStatus("Use F3 or F6 to read a namespace first.", p.explorer.app.theme.StatusLine)
		return
	}
	p.saveDetailScroll()
	p.detailView = (p.detailView + 1) % namespaceViewCount
	p.showDetailView()
}

func (p *namespacePicker) showDetailView() {
	title := "Topology"
	if p.detailView == namespaceRawView {
		title = "Raw namespace"
	}
	if p.comparing {
		title = "Compare"
		if p.detailView == namespaceRawView {
			title = "Raw comparison"
		}
	}
	p.details.SetTitle(title + " · PID " + p.detail.pid)
	p.updateActions()
	p.details.SetText(p.detailText[p.detailView])
	offset := p.detailScroll[p.detailView]
	p.details.ScrollTo(offset[0], offset[1])
}

func (p *namespacePicker) stopLoad() {
	if p.cancelLoad != nil {
		p.cancelLoad()
	}
}

func (p *namespacePicker) dismissAttach() {
	if p.confirming {
		p.confirming = false
		p.registration = nil
		p.cancelDiscovery()
		p.body.RemoveItem(p.exports)
		p.body.AddItem(p.details, 0, 2, false)
		p.service.SetVisible(false)
		p.updateActions()
		p.explorer.app.tviewApp.SetFocus(p.list.List)
	}
}

func (p *namespacePicker) attachAction() {
	process, ok := p.currentProcess()
	if p.scanning || !ok || p.selected == nil || *p.selected != process.processIdentity {
		p.setStatus("Inspect a process before attaching its export.", p.explorer.app.theme.Warning)
		return
	}
	if !p.confirming {
		p.confirming = true
		p.service.SetText("")
		p.service.SetVisible(true)
		p.updateActions()
		p.discoverExports()
		p.setStatus("PID "+p.selected.pid+" association unverified. F4 confirms.", p.explorer.app.theme.Warning)
		p.explorer.app.tviewApp.SetFocus(p.service)
		return
	}
	service := strings.TrimSpace(p.service.GetText())
	if !exportregistry.ServicePath(service) {
		p.setStatus("Enter a read-only service path of the form /srv/name.", p.explorer.app.theme.Warning)
		return
	}
	registration := p.registration
	p.dismissAttach()
	p.stopLoad()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelLoad = cancel
	identity := *p.selected
	e := p.explorer
	e.rememberPaths()
	history := e.history[service]
	p.setStatus("Opening "+service+"…", p.explorer.app.theme.StatusLine)
	go p.openExport(ctx, identity, service, registration, history)
}

func (p *namespacePicker) discoverExports() {
	p.body.RemoveItem(p.details)
	p.body.AddItem(p.exports, 0, 2, false)
	p.exports.Clear()
	p.exports.AddItem(tview.NewListItem("Scanning registrations…"))
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelDiscovery = cancel
	go func() {
		records, err := exportregistry.Discover(ctx)
		p.update(ctx, func() {
			p.showExports(records, err)
		})
	}()
}

func (p *namespacePicker) showExports(records []exportregistry.Record, err error) {
	p.exports.Clear()
	if err != nil {
		p.exports.AddItem(tview.NewListItem("Registration scan unavailable"))
		return
	}
	if len(records) == 0 {
		p.exports.AddItem(tview.NewListItem("No available registrations"))
		return
	}
	for _, record := range records {
		item := tview.NewListItem(tview.Escape(record.Endpoint))
		item.SetSecondaryText(tview.Escape(fmt.Sprintf("PID %d unverified · %s", record.TargetPID, record.Root)))
		item.SetReference(record)
		p.exports.AddItem(item)
	}
}

func (p *namespacePicker) chooseExport(item *tview.ListItem) {
	if item == nil {
		return
	}
	record, ok := item.GetReference().(exportregistry.Record)
	if !ok {
		return
	}
	if p.selected == nil || strconv.Itoa(record.TargetPID) != p.selected.pid {
		p.setStatus(fmt.Sprintf("Registration claims PID %d. Select that PID or enter the endpoint manually.", record.TargetPID), p.explorer.app.theme.StatusLine)
		return
	}
	p.service.SetText(record.Endpoint)
	p.registration = &record
	p.setStatus("Registered publisher will be checked. Target PID claim unverified.", p.explorer.app.theme.StatusLine)
	p.explorer.app.tviewApp.SetFocus(p.service)
}

func validateNamespaceAttachment(process processIdentity, endpoint string, expected exportregistry.Service, registration *exportregistry.Record) error {
	if err := process.validate(); err != nil {
		return err
	}
	if err := inspectNamespaceService(endpoint, expected); err != nil {
		return err
	}
	if registration != nil {
		if registration.Endpoint != endpoint || strconv.Itoa(registration.TargetPID) != process.pid {
			return fmt.Errorf("registration does not match the selected endpoint and PID")
		}
		return exportregistry.Validate(*registration, expected)
	}
	return nil
}

func (p *namespacePicker) openExport(ctx context.Context, process processIdentity, service string, registration *exportregistry.Record, history namespaceHistoryEntry) {
	expected, err := exportregistry.InspectService(service)
	if err == nil {
		err = validateNamespaceAttachment(process, service, expected, registration)
	}
	if err != nil {
		p.showError(ctx, err)
		return
	}
	if ctx.Err() != nil {
		return
	}
	export, err := startNamespaceExport(service, expected)
	if err != nil {
		p.showError(ctx, err)
		return
	}
	stop := context.AfterFunc(ctx, export.Close)
	workerOwnsExport := true
	defer func() {
		if workerOwnsExport {
			stop()
			export.Close()
		}
	}()
	if _, err := export.receive(); err != nil {
		p.showError(ctx, err)
		return
	}
	filesystem := model.NewPlan9DirectorySession(export)
	views, fallback, err := loadExportPaneViews(filesystem, history.pathsFor(expected))
	if err == nil {
		err = validateNamespaceAttachment(process, service, expected, registration)
	}
	if err != nil {
		p.showError(ctx, err)
		return
	}
	// QueueUpdate does not wait for the UI. Keep cancellation armed until
	// the queued update takes ownership of the helper.
	workerOwnsExport = false
	p.update(ctx, func() {
		if !stop() {
			return
		}
		e := p.explorer
		old := e.active
		e.active, e.readError = export, nil
		e.activeService, e.activeEndpoint, e.activePID = expected, service, process.pid
		e.activeRoot = ""
		e.activeDetail = fmt.Sprintf("Service owner %s checked against /srv. Operator-associated PID %s unverified.", expected.Owner, process.pid)
		if registration != nil {
			e.activeRoot = registration.Root
			e.activeDetail = fmt.Sprintf("Service owner %s checked. Publisher claim matches live PID %d. Target PID %s unverified.", expected.Owner, registration.PublisherPID, process.pid)
		}
		e.fallback = ""
		switch fallback {
		case [2]bool{true, true}:
			e.fallback = "A and B reset to /"
		case [2]bool{true, false}:
			e.fallback = "A reset to /"
		case [2]bool{false, true}:
			e.fallback = "B reset to /"
		}
		if e.fallback != "" {
			e.activeDetail = e.fallback + " because saved paths were unavailable. " + e.activeDetail
		}
		e.updateHeader()
		export.onAvailability = func(err error) {
			e.app.tviewApp.QueueUpdateDraw(func() {
				if e.active == export {
					e.readError = err
					e.updateHeader()
				}
			})
		}
		searchDone := e.app.installFilesystem(filesystem, views)
		e.closePicker()
		e.retire(old, searchDone)
	})
}

func (p *namespacePicker) returnLocal() {
	e := p.explorer
	p.stopLoad()
	if e.active == nil {
		p.setStatus("The local namespace is already active.", p.explorer.app.theme.StatusLine)
		return
	}
	if p.scanning {
		p.cancelScan()
		p.scanning = false
		p.updateProcessCount()
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelLoad = cancel
	paths := e.local
	p.setStatus("Returning to the local namespace…", p.explorer.app.theme.StatusLine)
	go func() {
		local := model.NewLocalFilesystemSession()
		views, err := loadPaneViews(local, paths[0], paths[1])
		if err != nil {
			p.showError(ctx, err)
			return
		}
		p.update(ctx, func() {
			old := e.active
			e.rememberPaths()
			e.active, e.readError = nil, nil
			searchDone := e.app.installFilesystem(local, views)
			e.updateHeader()
			e.closePicker()
			e.retire(old, searchDone)
		})
	}()
}

func (p *namespacePicker) showError(ctx context.Context, err error) {
	p.update(ctx, func() { p.setStatus("Error: "+err.Error(), p.explorer.app.theme.Error) })
}

func (p *namespacePicker) update(ctx context.Context, apply func()) {
	if ctx.Err() == nil {
		p.explorer.app.tviewApp.QueueUpdateDraw(func() {
			if p.explorer.app.BottomRow.BlocksContextChanges() {
				p.stopLoad()
				return
			}
			if ctx.Err() == nil {
				apply()
			}
		})
	}
}

func (p *namespacePicker) setStatus(text string, style tcell.Style) {
	p.status.SetTextColor(style.GetForeground())
	p.status.SetText(text)
}

func (p *namespacePicker) updateActions() {
	if p.bar == nil {
		return
	}
	attach, attachShort, exit, toggle, group := "F4 Attach", "F4 Atch", "Esc Exit", "Ctrl+T Raw", "Ctrl+G Group"
	if p.confirming {
		attach, attachShort, exit = "F4 Confirm", "F4 Conf", "Esc Cancel"
	}
	if p.detailView == namespaceRawView {
		toggle = "Ctrl+T View"
		if p.comparing {
			toggle = "Ctrl+T Diff"
		}
	}
	if p.grouping {
		group = "Ctrl+G Ungroup"
	}
	var actions []view.Action
	for _, action := range []view.Action{
		{Key: tcell.KeyF2, Label: "F2 Filter", ShortLabel: "F2 Filt"},
		{Key: tcell.KeyF3, Label: "F3 View"},
		{Key: tcell.KeyF4, Label: attach, ShortLabel: attachShort},
		{Key: tcell.KeyF5, Label: "F5 Refresh", ShortLabel: "F5 Ref"},
		{Key: tcell.KeyF6, Label: "F6 Compare", ShortLabel: "F6 Comp"},
		{Key: tcell.KeyCtrlL, Label: "Ctrl+L Local", ShortLabel: "^L Local"},
		{Key: tcell.KeyCtrlT, Label: toggle, ShortLabel: "^T " + strings.TrimPrefix(toggle, "Ctrl+T ")},
		{Key: tcell.KeyCtrlG, Label: group, ShortLabel: "^G " + strings.TrimPrefix(group, "Ctrl+G ")},
		{Key: tcell.KeyEscape, Label: exit},
	} {
		action.Run = func() { p.runAction(action.Key) }
		actions = append(actions, action)
	}
	p.bar.SetActions(actions...)
}

type namespaceLayout struct {
	*tview.Flex
	theme view.Theme
}

func (layout *namespaceLayout) compact() bool {
	_, _, width, height := layout.GetRect()
	return width < 8 || height < 10
}

func (layout *namespaceLayout) Draw(screen tcell.Screen) {
	if !layout.compact() {
		layout.Flex.Draw(screen)
		return
	}
	x, y, width, height := layout.GetRect()
	screen.HideCursor()
	if height > 0 {
		view.DrawLine(screen, x, y, width, view.SizeWarning, layout.theme.Warning)
	}
	if height > 1 {
		view.DrawLine(screen, x, y+height-1, width, "Esc Back", layout.theme.Footer)
	}
}

func (layout *namespaceLayout) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if layout.compact() {
			return true, nil
		}
		return layout.Flex.MouseHandler()(action, event, focus)
	}
}
