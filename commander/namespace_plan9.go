package commander

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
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

type namespacePicker struct {
	app        *Application
	list       *tview.List
	processes  []namespaceProcess
	details    *tview.TextView
	previous   tview.Primitive
	ctx        context.Context
	close      context.CancelFunc
	cancelRead context.CancelFunc
}

func (app *Application) addNamespaceHeader() {
	var picker *namespacePicker
	open := func() {
		if picker == nil {
			picker = app.openNamespacePicker()
		}
	}
	header := tview.NewButton("Namespace: current  [Ctrl+N]")
	header.SetSelectedFunc(open)
	app.flexLayout.AddItem(header, 1, 1, false)

	app.namespaceKey = func(event *tcell.EventKey) bool {
		if picker != nil {
			switch event.Key() {
			case tcell.KeyEscape:
				picker.close()
				app.pages.RemovePage(namespacePage)
				app.tviewApp.SetFocus(picker.previous)
				picker = nil
				return true
			case tcell.KeyTab, tcell.KeyBacktab:
				if picker.details.HasFocus() {
					app.tviewApp.SetFocus(picker.list)
				} else {
					app.tviewApp.SetFocus(picker.details)
				}
				return true
			case tcell.KeyEnter, tcell.KeyCtrlM, tcell.KeyCtrlJ:
				if picker.list.HasFocus() {
					picker.inspectSelected(picker.list.GetCurrentItemIndex())
					return true
				}
			}
			return false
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

func (app *Application) openNamespacePicker() *namespacePicker {
	ctx, cancel := context.WithCancel(context.Background())
	picker := &namespacePicker{
		app: app, previous: app.tviewApp.GetFocus(), ctx: ctx, close: cancel,
		list: tview.NewList(), details: tview.NewTextView(),
	}
	picker.list.ShowSecondaryText(false)
	picker.list.SetBorder(true)
	picker.list.SetTitle("Processes")
	picker.list.SetSelectedFunc(func(index int, _ *tview.ListItem) { picker.inspectSelected(index) })
	picker.details.SetBorder(true)
	picker.details.SetTitle("Namespace")
	picker.details.SetDynamicColors(false)
	picker.details.SetScrollable(true)
	picker.details.SetText("Loading processes…")

	keys := tview.NewTextView()
	keys.SetText("Enter inspect   Tab switch focus   Esc close")
	body := tview.NewFlex()
	body.SetDirection(tview.FlexColumn)
	body.AddItem(picker.list, 0, 1, true)
	body.AddItem(picker.details, 0, 2, false)
	page := tview.NewFlex()
	page.SetDirection(tview.FlexRow)
	page.AddItem(body, 0, 1, true)
	page.AddItem(keys, 1, 0, false)
	app.pages.AddPage(namespacePage, page, true, true)
	app.tviewApp.SetFocus(picker.list)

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

func (picker *namespacePicker) inspectSelected(index int) {
	if index < 0 || index >= len(picker.processes) {
		return
	}
	pid := picker.processes[index].pid
	if picker.cancelRead != nil {
		picker.cancelRead()
	}
	ctx, cancel := context.WithCancel(picker.ctx)
	picker.cancelRead = cancel
	picker.details.SetTitle("Namespace of PID " + pid)
	picker.details.SetText("Reading namespace for PID " + pid + "…")
	picker.details.ScrollToBeginning()
	go func() {
		data, err := os.ReadFile("/proc/" + pid + "/ns")
		picker.update(ctx, func() {
			if err != nil {
				picker.details.SetText(fmt.Sprintf("Cannot read namespace for PID %s: %v", pid, err))
				return
			}
			picker.details.SetText("Browse unavailable.\n\n" + string(data))
			picker.details.ScrollToBeginning()
		})
	}()
}

func (picker *namespacePicker) update(ctx context.Context, apply func()) {
	if ctx.Err() == nil {
		picker.app.tviewApp.QueueUpdateDraw(func() {
			if ctx.Err() == nil {
				apply()
			}
		})
	}
}
