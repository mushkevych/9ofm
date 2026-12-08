package commander

import (
	"testing"
	"testing/fstest"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/filesearch"
)

func TestApplicationFileSearchDispatch(t *testing.T) {
	dir := t.TempDir()
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	first := model.NewReadOnlyFilesystemSession(fstest.MapFS{"search/old": {}})
	second := model.NewReadOnlyFilesystemSession(fstest.MapFS{"search/new": {}})
	if err := app.switchFilesystem(first, "/search", "/search"); err != nil {
		t.Fatal(err)
	}
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 99, Y: 36}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	ui.SetScreen(screen)

	query := filesearch.Query{Root: "/search", Pattern: "*", IncludeFiles: true}
	started := make(chan error, 1)
	completed := make(chan controller.SearchSession, 1)
	ui.QueueUpdate(func() {
		started <- app.startFileSearch(query, func() {
			s := app.searches.Session()
			if s.Status != controller.SearchRunning {
				completed <- *s
			}
		})
	})
	runErr := make(chan error, 1)
	go func() { runErr <- app.Run() }()
	defer func() {
		ui.Stop()
		select {
		case err := <-runErr:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("UI did not stop")
		}
	}()
	select {
	case err := <-started:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI did not start search")
	}
	select {
	case s := <-completed:
		if s.Status != controller.SearchCompleted || s.ContextID != first.ContextID() ||
			s.Pane != app.AlphaPanel.Name() || len(s.Report.Results) != 1 ||
			s.Report.Results[0].FullPath != "/search/old" {
			t.Fatalf("search update = %+v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI did not receive terminal search update")
	}

	switched := make(chan bool, 1)
	ui.QueueUpdate(func() {
		err := app.switchFilesystem(second, "/search", "/search")
		switched <- err == nil && app.searches.Session() == nil
	})
	select {
	case ok := <-switched:
		if !ok {
			t.Fatal("switching contexts retained obsolete search results")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UI did not switch contexts")
	}
}
