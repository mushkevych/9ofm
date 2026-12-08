package commander

import (
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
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

func TestFileSearchTerminalWorkflow(t *testing.T) {
	for _, size := range [][2]int{{80, 36}, {120, 48}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			testFileSearchTerminalWorkflow(t, size)
		})
	}
}

func testFileSearchTerminalWorkflow(t *testing.T, size [2]int) {
	dir := t.TempDir()
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	longName := strings.Repeat("長", 64) + ".go"
	session := model.NewReadOnlyFilesystemSession(fstest.MapFS{
		"project/one/duplicate.go": {}, "project/two/duplicate.go": {}, "project/" + longName: {},
	})
	if err := app.switchFilesystem(session, "/project", "/project"); err != nil {
		t.Fatal(err)
	}
	terminal := vt.NewMockTerm(vt.MockOptSize{X: vt.Col(size[0]), Y: vt.Row(size[1])})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptNegotiation(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	ui.SetScreen(screen)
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

	const f11, f10, f9 = "\x1b[23~", "\x1b[21~", "\x1b[20~"
	await := func(description string, condition func() bool) {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for time.Now().Before(end) {
			reply := make(chan bool, 1)
			ui.QueueUpdate(func() { reply <- condition() })
			select {
			case ok := <-reply:
				if ok {
					return
				}
			case <-time.After(time.Until(end)):
				t.Fatalf("UI stalled waiting for %s", description)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", description)
	}
	front := func(want string) bool {
		name, _ := app.pages.GetFrontPage()
		return name == want
	}
	terminal.SendRaw([]byte(f11))
	await("F11 search form and defaults", func() bool {
		if !front(fileSearchFormPage) {
			return false
		}
		fields := app.fileSearch.form.dialog.GetForm()
		return fields.GetFormItem(0).(*tview.InputField).GetText() == "/project" &&
			fields.GetFormItem(1).(*tview.InputField).GetText() == "*"
	})
	setPattern := func(pattern string) {
		ui.QueueUpdate(func() {
			app.fileSearch.form.dialog.GetForm().GetFormItem(1).(*tview.InputField).SetText(pattern)
		})
	}
	setPattern("[")
	terminal.SendRaw([]byte("\r"))
	await("invalid glob in the search form", func() bool {
		s := app.searches.Session()
		return front(fileSearchFormPage) && s != nil && s.Status == controller.SearchFailed &&
			s.Err != nil && strings.Contains(s.Err.Error(), "invalid glob")
	})
	setPattern("*.go")
	terminal.SendRaw([]byte("\r"))
	await("completed results", func() bool {
		s := app.fileSearch.session
		if !front(fileSearchResultsPage) || s == nil || s.Status != controller.SearchCompleted {
			return false
		}
		_, _, w, h := app.fileSearch.results.GetRect()
		return len(s.Report.Results) == 3 && w == size[0] && h == size[1]
	})
	terminal.SendRaw([]byte(f9))
	await("sorting dialog", func() bool { return front(fileSearchSortPage) })
	ui.QueueUpdate(func() {
		_, primitive := app.pages.GetFrontPage()
		dialog := primitive.(*view.Dialog)
		dialog.GetForm().GetFormItem(0).(*tview.DropDown).SetCurrentOption(int(view.SearchPath))
		dialog.SetFocus(1)
		ui.SetFocus(dialog)
	})
	terminal.SendRaw([]byte("\r"))
	await("path order", func() bool {
		return front(fileSearchResultsPage) && app.fileSearch.results.SortOrder() == view.SearchPath
	})
	terminal.SendRaw([]byte("\x1b[F"))
	await("selection of long Unicode path", func() bool {
		result, ok := app.fileSearch.results.Selected()
		return ok && result.FullPath == "/project/"+longName
	})
	terminal.SendRaw([]byte(f10))
	await("back to file manager", func() bool { return front(mainPage) })
	terminal.SendRaw([]byte(f9))
	await("F9 results fallback and restored selection", func() bool {
		result, ok := app.fileSearch.results.Selected()
		return front(fileSearchResultsPage) && ok && result.FullPath == "/project/"+longName
	})
	terminal.SendRaw([]byte(f10))
	await("back before Ctrl+F11", func() bool { return front(mainPage) })
	terminal.SendRaw([]byte("\x1b[23;5~"))
	await("Ctrl+F11 reopens existing results", func() bool { return front(fileSearchResultsPage) })
	terminal.SendRaw([]byte(f11))
	await("prepopulated search form", func() bool {
		return front(fileSearchFormPage) &&
			app.fileSearch.form.dialog.GetForm().GetFormItem(1).(*tview.InputField).GetText() == "*.go"
	})
	terminal.SendRaw([]byte("\x1b"))
	await("cancel returns to existing results", func() bool {
		return front(fileSearchResultsPage) && len(app.fileSearch.session.Report.Results) == 3
	})
}

type blockedSearchTree struct {
	tree    fstest.MapFS
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (f *blockedSearchTree) Stat(name string) (fs.FileInfo, error) {
	return fs.Stat(f.tree, name)
}

func (f *blockedSearchTree) Lstat(name string) (fs.FileInfo, error) {
	if name == "project/z" {
		f.once.Do(func() { close(f.entered) })
		<-f.release
	}
	return fs.Lstat(f.tree, name)
}

func (f *blockedSearchTree) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(f.tree, name)
}

func TestFileSearchReplacesOnlyAfterWorkerStops(t *testing.T) {
	dir := t.TempDir()
	ui := tview.NewApplication()
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	queue := make(chan func(), 4)
	app.searches = controller.NewFileSearchController(func(apply func()) { queue <- apply })
	backend := &blockedSearchTree{
		tree:    fstest.MapFS{"project/a": {}, "project/z": {}},
		entered: make(chan struct{}), release: make(chan struct{}),
	}
	var release sync.Once
	defer release.Do(func() { close(backend.release) })
	if err := app.switchFilesystem(model.NewReadOnlyDirectorySession(backend), "/project", "/project"); err != nil {
		t.Fatal(err)
	}
	await := func(condition func() bool) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for !condition() {
			select {
			case apply := <-queue:
				apply()
			case <-timeout:
				t.Fatal("search did not reach expected state")
			}
		}
	}
	selectButton := func(index int) {
		t.Helper()
		_, primitive := app.pages.GetFrontPage()
		button := primitive.(*view.Dialog).GetForm().GetButton(index)
		button.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), ui.SetFocus)
	}
	query := filesearch.Query{Root: "/project", Pattern: "*", IncludeFiles: true}
	app.openFileSearch()
	app.submitFileSearch(app.fileSearch.form, query)
	select {
	case <-backend.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("search did not enter blocked call")
	}
	await(func() bool { return app.fileSearch.results != nil })
	old := app.fileSearch.session
	app.backFromFileSearch()
	if old.Status != controller.SearchRunning {
		t.Fatalf("returning to commander changed running search: %s", old.Status)
	}
	app.reopenFileSearch()
	app.openFileSearch()
	query.Pattern = "a"
	app.submitFileSearch(app.fileSearch.form, query)
	name, _ := app.pages.GetFrontPage()
	if name != fileSearchConfirmPage || old.Status != controller.SearchRunning {
		t.Fatal("running search was replaced without confirmation")
	}
	selectButton(0)
	if app.searches.Session() != old || old.Status != controller.SearchCancelling {
		t.Fatal("replacement did not wait for the cancelled worker")
	}
	release.Do(func() { close(backend.release) })
	await(func() bool {
		s := app.fileSearch.session
		return s != old && s.Status == controller.SearchCompleted
	})
	if old.Status != controller.SearchCancelled || len(old.Report.Results) != 1 ||
		len(app.fileSearch.session.Report.Results) != 1 || app.fileSearch.session.Query.Pattern != "a" {
		t.Fatal("replacement lost prior partial results or did not use the new query")
	}
}
