package commander

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

func TestNamespaceProcessFiltering(t *testing.T) {
	name, user := parseNamespaceProcessStatus(fmt.Sprintf("%-27s %-27s Running", "Rio desktop", "Glenda"))
	if name != "Rio desktop" || user != "Glenda" {
		t.Fatalf("status fields = %q, %q", name, user)
	}
	if name, user := parseNamespaceProcessStatus("short"); name != "short" || user != "" {
		t.Fatalf("short status fields = %q, %q", name, user)
	}
	processes := []namespaceProcess{
		{processIdentity: processIdentity{pid: "10"}, number: 10, name: "Rc", user: "eve"},
		{processIdentity: processIdentity{pid: "2"}, number: 2, name: name, user: user},
		{processIdentity: processIdentity{pid: "101"}, number: 101, name: "Acme", user: "Glenda"},
	}
	sortNamespaceProcesses(processes)
	for _, test := range []struct {
		query string
		pids  []string
	}{
		{"", []string{"2", "10", "101"}},
		{"101", []string{"101"}},
		{"10", []string{"10", "101"}},
		{" rIO ", []string{"2"}},
		{"lend", []string{"2", "101"}},
		{"unknown", nil},
	} {
		var pids []string
		for _, process := range filterNamespaceProcesses(processes, test.query) {
			pids = append(pids, process.pid)
		}
		if !slices.Equal(pids, test.pids) {
			t.Errorf("filter %q = %v, want %v", test.query, pids, test.pids)
		}
	}
}

func TestNamespacePickerRefreshSelection(t *testing.T) {
	ui := tview.NewApplication()
	app, err := NewApplication(ui, t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	explorer := &namespaceExplorer{app: app}
	picker := explorer.newPicker()
	t.Cleanup(picker.close)
	for i := 1; i <= 200; i++ {
		picker.processes = append(picker.processes, namespaceProcess{
			processIdentity: processIdentity{pid: fmt.Sprint(i), qid: syscall.Qid{Path: uint64(i), Vers: 1}},
			number:          uint64(i), name: "rc", user: "glenda",
		})
	}
	picker.list.SetRect(0, 0, 30, 20)
	picker.updateProcessList("")
	picker.list.SetCurrentItem(99)
	picker.list.SetOffset(90, 0)
	selected := picker.processes[99].processIdentity

	picker.processes = picker.processes[1:]
	picker.updateProcessList("")
	current, ok := picker.currentProcess()
	if !ok || current.processIdentity != selected {
		t.Fatalf("selection after removing an earlier row = %v (%v)", current, ok)
	}
	if row, _ := picker.list.GetOffset(); row != 90 {
		t.Fatalf("process scroll offset = %d, want 90", row)
	}

	picker.runAction(tcell.KeyF2)
	if ui.GetFocus() != picker.filter {
		t.Fatal("F2 did not focus the filter")
	}
	picker.filter.SetText("no match")
	if len(picker.visible) != 0 || picker.count.GetText(true) != "0 of 199 processes" {
		t.Fatal("filter did not report the empty result")
	}
	if !picker.handleKey(tcell.KeyEnter) || ui.GetFocus() != picker.list.List || picker.cancelLoad != nil {
		t.Fatal("Enter in the filter did not return to the list")
	}
	picker.filter.SetText("")
	current, ok = picker.currentProcess()
	if !ok || current.processIdentity != selected {
		t.Fatal("clearing the filter did not restore the selected identity")
	}

	request, cancel := context.WithCancel(picker.ctx)
	defer cancel()
	picker.detail = selected
	picker.selected = &selected
	picker.cancelRead = cancel
	picker.processes = slices.Clone(picker.processes)
	picker.processes[98].qid.Vers++
	picker.updateProcessList("")
	if current, ok := picker.currentProcess(); ok {
		t.Fatalf("reused PID was selected automatically: %v", current)
	}
	if request.Err() == nil || picker.selected != nil {
		t.Fatal("process identity change retained the old detail read or attachment")
	}
	picker.list.SetCurrentItem(99)
	current, ok = picker.currentProcess()
	if !ok || current.pid != selected.pid || current.processIdentity == selected {
		t.Fatal("replacement PID was not available for explicit selection")
	}
}

func TestNamespaceProcessProviderIdentity(t *testing.T) {
	processes, err := listNamespaceProcesses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	pid := fmt.Sprint(os.Getpid())
	i := slices.IndexFunc(processes, func(process namespaceProcess) bool { return process.pid == pid })
	if i < 0 || processes[i].name == "" || processes[i].user == "" {
		t.Fatalf("current process %s missing or incomplete in provider results", pid)
	}
	identity := processes[i].processIdentity
	if _, err := readNamespaceDescription(context.Background(), identity); err != nil {
		t.Fatal(err)
	}
	views, err := readNamespaceViews(context.Background(), identity, true)
	if err != nil || !strings.Contains(views[namespaceTopologyView], "No recorded operation changes.") ||
		!strings.Contains(views[namespaceRawView], "Selected namespace (PID "+pid+")") {
		t.Fatalf("self-comparison describes changes or omits raw source: %v, %s", err, views[namespaceTopologyView])
	}
	reused := identity
	reused.qid.Vers++
	if _, err := readNamespaceDescription(context.Background(), reused); err == nil {
		t.Fatal("description read accepted a different process identity")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := listNamespaceProcesses(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled enumeration returned %v", err)
	}
	if _, err := readNamespaceDescription(ctx, identity); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled inspection returned %v", err)
	}
}
