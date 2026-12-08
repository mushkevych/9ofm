package controller

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/fileops"
)

func TestOperationWorkerCancellationAndModalIsolation(t *testing.T) {
	for _, cancelKey := range []tcell.Key{tcell.KeyEscape, tcell.KeyEnter} {
		t.Run(tcell.NewEventKey(cancelKey, "", tcell.ModNone).Name(), func(t *testing.T) {
			testOperationWorker(t, cancelKey)
		})
	}
}

func testOperationWorker(t *testing.T, cancelKey tcell.Key) {
	app := tview.NewApplication()
	pages := tview.NewPages()
	commands := NewFxxController(app, pages)
	commands.EnableOperationWorkers()
	panes := [2]*FilePanelController{NewFilePanelController("source"), NewFilePanelController("target")}
	filesystem := model.NewLocalFilesystemSession()
	source, dest := filepath.Join(t.TempDir(), "source"), filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(source, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{source, dest} {
		tree, err := filesystem.ReadFileTree(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		v, err := view.NewFileTreeView(tree)
		if err != nil {
			t.Fatal(err)
		}
		panes[i].InstallFilesystem(filesystem, v)
	}
	panes[0].table.Select(2, 0)
	commands.SetFilePanels(panes[0], panes[1])
	pages.AddPage("main", panes[0].GraphicElement(), true, true)
	app.SetRoot(pages, true)
	app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if commands.HandleKey(event.Key()) {
			return nil
		}
		return event
	})
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 99, Y: 24}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	app.SetScreen(screen)

	started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseWorker()
	startResult := make(chan error, 1)
	app.QueueUpdate(func() {
		op, err := commands.captureFileOperation(true)
		if err == nil {
			err = commands.runOperation("Move", dest, op, func(ctx context.Context) (fileops.Result, error) {
				close(started)
				<-ctx.Done()
				close(canceled)
				<-release
				return fileops.Result{}, ctx.Err()
			})
		}
		startResult <- err
	})
	runErr := make(chan error, 1)
	go func() { runErr <- app.Run() }()
	defer app.Stop()
	select {
	case err := <-startResult:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("operation did not start")
	}
	awaitOperationTest(t, started)
	checked := make(chan bool, 1)
	app.QueueUpdate(func() {
		blocked := commands.HandleKey(tcell.KeyF10) && commands.HandleKey(tcell.KeyF6)
		page, _ := pages.GetFrontPage()
		checked <- blocked && page == "fileOperationProgress" && commands.OperationActive()
	})
	select {
	case ok := <-checked:
		if !ok {
			t.Fatal("progress did not block competing commands")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI loop stalled during operation")
	}
	app.QueueEvent(tcell.NewEventKey(cancelKey, "", tcell.ModNone))
	awaitOperationTest(t, canceled)
	checked = make(chan bool, 1)
	app.QueueUpdate(func() {
		page, _ := pages.GetFrontPage()
		checked <- page == "fileOperationProgress" && commands.OperationActive()
	})
	select {
	case ok := <-checked:
		if !ok {
			t.Fatal("progress dismissed before the worker finished")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI stalled while waiting for cancellation")
	}
	if cancelKey == tcell.KeyEscape {
		releaseWorker()
		deadline := time.After(5 * time.Second)
		for {
			app.QueueUpdate(func() {
				page, _ := pages.GetFrontPage()
				checked <- page == "fileOperationError" && !commands.OperationActive()
			})
			if <-checked {
				break
			}
			select {
			case <-deadline:
				t.Fatal("worker completion did not reach UI")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	app.Stop()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI loop did not stop")
	}
	releaseWorker()
	finished := make(chan struct{})
	go func() {
		commands.StopOperations()
		close(finished)
	}()
	awaitOperationTest(t, finished)
}

func awaitOperationTest(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("operation signal timed out")
	}
}
