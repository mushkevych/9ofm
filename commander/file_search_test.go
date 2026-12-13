package commander

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	// Queued updates and terminal input are handled by separate channels.
	updateUI := func(description string, update func()) {
		t.Helper()
		done := make(chan struct{})
		ui.QueueUpdate(func() {
			update()
			close(done)
		})
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("UI stalled while %s", description)
		}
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
		updateUI("setting the search pattern", func() {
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
	updateUI("setting the sort order", func() {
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

func showSearchFixture(t *testing.T, app *Application, root string, pane *controller.FilePanelController) *view.SearchResults {
	t.Helper()
	query := filesearch.Query{Root: root, Pattern: "*", Recursive: true, IncludeFiles: true, IncludeDirectories: true}
	report, err := app.filesystem.Search(query)
	if err != nil {
		t.Fatal(err)
	}
	app.fileSearch.session = &controller.SearchSession{
		ContextID: app.filesystem.ContextID(), Pane: pane.Name(), Report: report, Query: query,
		Status: controller.SearchCompleted, Started: time.Now(),
	}
	app.fileSearch.focus = app.tviewApp.GetFocus()
	app.installSearchResults()
	page := app.fileSearch.results
	page.SetRect(0, 0, 72, 9)
	page.SetSort(view.SearchPath)
	return page
}

func searchActionKey(app *Application, key tcell.Key, text string) {
	event := app.tviewApp.GetInputCapture()(tcell.NewEventKey(key, text, tcell.ModNone))
	if event != nil {
		app.tviewApp.GetFocus().InputHandler()(event, app.tviewApp.SetFocus)
	}
}

func checkSearchActionPage(t *testing.T, app *Application, want string) tview.Primitive {
	t.Helper()
	name, page := app.pages.GetFrontPage()
	if name != want {
		t.Fatalf("front page = %q, want %q", name, want)
	}
	return page
}

func TestFileSearchOpensAndLocatesOriginalEntry(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("9OFM_RECOVERY_DIR", filepath.Join(t.TempDir(), "recovery"))
	one := filepath.Join(dir, "one")
	two := filepath.Join(dir, "two"+strings.Repeat("x", 36))
	target := filepath.Join(two, "duplicate")
	for name, contents := range map[string]string{filepath.Join(one, "duplicate"): "first", target: "second"} {
		if err := os.Mkdir(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app, err := NewApplication(tview.NewApplication(), dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	results := showSearchFixture(t, app, dir, app.BetaPanel)
	key := func(k tcell.Key) { searchActionKey(app, k, "") }
	key(tcell.KeyEnd)
	for range 30 {
		key(tcell.KeyRight)
	}
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 72, Y: 9}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	row := func(y int) string {
		var line strings.Builder
		for x := range 72 {
			cell, _, _ := screen.Get(x, y)
			line.WriteString(cell)
		}
		return line.String()
	}
	results.Draw(screen)
	firstVisible := row(4)
	if !strings.Contains(firstVisible, "…") || !strings.Contains(firstVisible, "two") {
		t.Fatalf("expected scrolled paths, got %q", firstVisible)
	}
	checkRestored := func() {
		t.Helper()
		if checkSearchActionPage(t, app, fileSearchResultsPage) != results || app.tviewApp.GetFocus() != results {
			t.Fatal("results page and focus were not restored")
		}
		result, ok := results.Selected()
		if !ok || result.FullPath != target {
			t.Fatalf("restored selection = %+v", result)
		}
		results.Draw(screen)
		if got := row(4); got != firstVisible {
			t.Fatalf("restored viewport row = %q, want %q", got, firstVisible)
		}
	}
	key(tcell.KeyF3)
	viewer := checkSearchActionPage(t, app, fileViewerPage)
	viewer.SetRect(0, 0, 72, 9)
	viewer.Draw(screen)
	if !strings.Contains(row(1), "second") {
		t.Fatalf("viewer did not open the second duplicate: %q", row(1))
	}
	key(tcell.KeyF10)
	checkRestored()

	key(tcell.KeyF4)
	editor := checkSearchActionPage(t, app, fileEditorPage).(*view.EditorPage)
	editor.SetRect(0, 0, 72, 9)
	if got := string(editor.EditedBytes()); got != "second" {
		t.Fatalf("editor contents = %q", got)
	}
	searchActionKey(app, tcell.KeyRune, "X")
	key(tcell.KeyF2)
	checkSearchActionPage(t, app, fileEditorPage)
	key(tcell.KeyEscape)
	checkRestored()
	result, _ := results.Selected()
	if disk, err := os.ReadFile(target); err != nil || string(disk) != "Xsecond" || result.Info.Size() != int64(len(disk)) {
		t.Fatalf("saved file = %q, err = %v, result size = %d", disk, err, result.Info.Size())
	}
	if err := app.filesystem.ValidateSearchResult(result); err != nil {
		t.Fatalf("saved result failed revalidation: %v", err)
	}
	key(tcell.KeyUp)
	key(tcell.KeyEnter)
	checkSearchActionPage(t, app, mainPage)
	if app.activeFilePanel != app.BetaPanel || app.BetaPanel.GetPwd() != dir ||
		app.BetaPanel.GetSelectedFileNode().AbsPath() != two || app.AlphaPanel.GetPwd() != dir {
		t.Fatal("Enter did not select the directory in its originating pane")
	}
	key(tcell.KeyF9)
	key(tcell.KeyEnd)
	key(tcell.KeyEnter)
	checkSearchActionPage(t, app, mainPage)
	if app.BetaPanel.GetPwd() != two || app.BetaPanel.GetSelectedFileNode().AbsPath() != target || app.AlphaPanel.GetPwd() != dir {
		t.Fatal("Enter did not select the file in its containing directory")
	}
}

func TestFileSearchRejectsDeletedAndReplacedResults(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "source")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApplication(tview.NewApplication(), dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	showSearchFixture(t, app, dir, app.AlphaPanel)
	if err := os.Rename(target, filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	key := func(k tcell.Key) { searchActionKey(app, k, "") }
	key(tcell.KeyEnter)
	checkSearchActionPage(t, app, viewerDialogPage)
	key(tcell.KeyEscape)
	checkSearchActionPage(t, app, fileSearchResultsPage)
	if err := os.WriteFile(target, []byte("replaced"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []tcell.Key{tcell.KeyEnter, tcell.KeyF3, tcell.KeyF4} {
		key(action)
		checkSearchActionPage(t, app, viewerDialogPage)
		key(tcell.KeyEscape)
		checkSearchActionPage(t, app, fileSearchResultsPage)
	}
}

func TestFileSearchReadOnlyAndDetachedContext(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "source")
	if err := os.WriteFile(target, []byte{0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApplication(tview.NewApplication(), dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	local := app.filesystem
	attached := model.NewReadOnlyFilesystemSession(fstest.MapFS{
		strings.TrimPrefix(target, "/"): {Data: []byte("attachment")},
	})
	if err := app.switchFilesystem(attached, dir, dir); err != nil {
		t.Fatal(err)
	}
	results := showSearchFixture(t, app, dir, app.AlphaPanel)
	selected, _ := results.Selected()
	key := func(k tcell.Key) { searchActionKey(app, k, "") }
	key(tcell.KeyF4)
	checkSearchActionPage(t, app, viewerDialogPage)
	key(tcell.KeyEscape)
	checkSearchActionPage(t, app, fileSearchResultsPage)
	key(tcell.KeyF3)
	checkSearchActionPage(t, app, fileViewerPage)
	if err := app.switchFilesystem(local, dir, dir); err != nil {
		t.Fatal(err)
	}
	key(tcell.KeyF10)
	checkSearchActionPage(t, app, mainPage)
	if app.pages.HasPage(fileSearchResultsPage) || app.tviewApp.GetFocus() != app.AlphaPanel.GraphicElement() {
		t.Fatal("closing the viewer restored detached results")
	}
	if err := local.ValidateSearchResult(selected); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("detached validation = %v", err)
	}
}
