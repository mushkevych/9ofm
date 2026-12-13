package commander

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"

	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"
)

func searchOperationFixture(t *testing.T, entries map[string]string) (*Application, string, string, *view.SearchResults) {
	t.Helper()
	left, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	right, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for relative, body := range entries {
		name := filepath.Join(left, relative)
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app, err := NewApplication(tview.NewApplication(), left, right)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app, left, right, showSearchFixture(t, app, left, app.AlphaPanel)
}

func markSearchPath(t *testing.T, app *Application, results *view.SearchResults, path string) {
	t.Helper()
	searchActionKey(app, tcell.KeyHome, "")
	for range len(app.fileSearch.session.Report.Results) {
		if result, ok := results.Selected(); ok && result.FullPath == path {
			searchActionKey(app, tcell.KeyInsert, "")
			return
		}
		searchActionKey(app, tcell.KeyDown, "")
	}
	t.Fatalf("no result for %s", path)
}

func checkSearchFile(t *testing.T, name, want string) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || string(got) != want {
		t.Fatalf("read %q = %q, %v, want %q", name, got, err, want)
	}
}

func TestSearchBatchCopyUsesOriginAndNormalizesDescendants(t *testing.T) {
	app, left, right, results := searchOperationFixture(t, map[string]string{"one/a": "child", "two/b": "second"})
	markSearchPath(t, app, results, filepath.Join(left, "one"))
	markSearchPath(t, app, results, filepath.Join(left, "one", "a"))
	markSearchPath(t, app, results, filepath.Join(left, "two", "b"))
	results.SetSort(view.SearchSize)
	// Leave and reopen from the opposite pane. The destination is still
	// determined by the pane that originated the search.
	searchActionKey(app, tcell.KeyF10, "")
	searchActionKey(app, tcell.KeyTab, "")
	searchActionKey(app, tcell.KeyF9, "")
	searchActionKey(app, tcell.KeyF5, "")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, fileSearchResultsPage)
	checkSearchFile(t, filepath.Join(right, "one", "a"), "child")
	checkSearchFile(t, filepath.Join(right, "b"), "second")
	if _, err := os.Stat(filepath.Join(right, "a")); !os.IsNotExist(err) {
		t.Fatalf("covered child copied on its own: %v", err)
	}
	if len(results.OperationSelection()) != 3 {
		t.Fatal("copy lost marks")
	}
}

func TestSearchBatchDuplicateNamesAndPartialMove(t *testing.T) {
	app, left, right, results := searchOperationFixture(t, map[string]string{
		"one/dup": "first", "two/dup": "second", "two/unique": "third",
	})
	one, two := filepath.Join(left, "one", "dup"), filepath.Join(left, "two", "dup")
	unique := filepath.Join(left, "two", "unique")
	markSearchPath(t, app, results, one)
	markSearchPath(t, app, results, two)
	searchActionKey(app, tcell.KeyF5, "")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, "fileOperationError")
	if _, err := os.Stat(filepath.Join(right, "dup")); !os.IsNotExist(err) {
		t.Fatalf("duplicate batch made a partial copy: %v", err)
	}
	searchActionKey(app, tcell.KeyEscape, "")
	markSearchPath(t, app, results, two) // unmark
	markSearchPath(t, app, results, unique)
	collision := filepath.Join(right, "dup")
	if err := os.WriteFile(collision, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	searchActionKey(app, tcell.KeyF6, "")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, "fileOperationError")
	if form := operationModal(t, app); form.GetButtonCount() != 1 || form.GetButton(0).GetLabel() != "OK" {
		t.Fatal("a move collision without changes should not offer Recovery details")
	}
	checkSearchFile(t, collision, "existing")
	checkSearchFile(t, one, "first")
	checkSearchFile(t, filepath.Join(right, "unique"), "third")
	searchActionKey(app, tcell.KeyEscape, "")
	checkSearchActionPage(t, app, fileSearchResultsPage)
	if slices.ContainsFunc(app.fileSearch.session.Report.Results, func(result filesearch.Result) bool {
		return result.FullPath == unique
	}) {
		t.Fatal("moved file remains in search results")
	}
	if marked := results.OperationSelection(); len(marked) != 1 || marked[0].FullPath != one {
		t.Fatalf("retained marks = %+v", marked)
	}
}

func TestSearchRenameAndDeleteReconcileResults(t *testing.T) {
	app, left, _, results := searchOperationFixture(t, map[string]string{"one/a": "child", "b": "second"})
	old := filepath.Join(left, "b")
	markSearchPath(t, app, results, old)
	searchActionKey(app, tcell.KeyF2, "")
	form := operationModal(t, app)
	form.GetFormItem(0).(*tview.InputField).SetText("c")
	pressOperationButton(app, form.GetButton(0))
	checkSearchActionPage(t, app, fileSearchResultsPage)
	if marked := results.OperationSelection(); len(marked) != 1 || marked[0].FullPath != filepath.Join(left, "c") {
		t.Fatalf("rename did not retain the result and its mark: %+v", marked)
	}
	searchActionKey(app, tcell.KeyCtrlA, "")
	if marked := results.OperationSelection(); len(marked) != 3 {
		t.Fatalf("select all marked %d entries", len(marked))
	}
	searchActionKey(app, tcell.KeyF8, "")
	pressOperationButton(app, operationModal(t, app).GetButton(1))
	checkSearchActionPage(t, app, fileSearchResultsPage)
	checkSearchFile(t, filepath.Join(left, "c"), "second")
	searchActionKey(app, tcell.KeyF8, "")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, fileSearchResultsPage)
	if len(app.fileSearch.session.Report.Results) != 0 {
		t.Fatal("deleted entries remain in results")
	}
	if files, err := os.ReadDir(left); len(files) != 0 || err != nil {
		t.Fatalf("after delete: %v, %v", files, err)
	}
}

func TestSearchMoveReplaceAndStaleConfirmation(t *testing.T) {
	app, left, right, results := searchOperationFixture(t, map[string]string{"a": "original"})
	t.Setenv("9OFM_RECOVERY_DIR", filepath.Join(t.TempDir(), "recovery"))
	source, destination := filepath.Join(left, "a"), filepath.Join(right, "a")
	if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	searchActionKey(app, tcell.KeyF6, "")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, "formReplace")
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, fileSearchResultsPage)
	checkSearchFile(t, destination, "original")
	if _, ok := results.Selected(); ok {
		t.Fatal("replaced move left a source row")
	}

	if err := os.WriteFile(source, []byte("new result"), 0o600); err != nil {
		t.Fatal(err)
	}
	showSearchFixture(t, app, left, app.AlphaPanel)
	searchActionKey(app, tcell.KeyF8, "")
	if err := os.Rename(source, filepath.Join(left, "saved")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	checkSearchActionPage(t, app, "fileOperationError")
	checkSearchFile(t, source, "replacement")
}

func TestSearchMutationsWaitForTraversal(t *testing.T) {
	app, _, _, _ := searchOperationFixture(t, map[string]string{"a": "original"})
	gate := &blockedSearchTree{
		tree:    fstest.MapFS{"project/a": {}, "project/z": {}},
		entered: make(chan struct{}), release: make(chan struct{}),
	}
	defer close(gate.release)
	query := filesearch.Query{Root: "/project", Pattern: "*", IncludeFiles: true}
	if err := app.searches.Start(model.NewReadOnlyDirectorySession(gate), app.AlphaPanel.Name(), query, nil); err != nil {
		t.Fatal(err)
	}
	for _, action := range []tcell.Key{tcell.KeyF2, tcell.KeyF4, tcell.KeyF5, tcell.KeyF6, tcell.KeyF8} {
		searchActionKey(app, action, "")
		checkSearchActionPage(t, app, viewerDialogPage)
		searchActionKey(app, tcell.KeyEscape, "")
	}
	app.searches.Cancel()
	if s := app.searches.Session(); s.Status != controller.SearchCancelling {
		t.Fatalf("status = %s", s.Status)
	}
	searchActionKey(app, tcell.KeyF8, "")
	checkSearchActionPage(t, app, viewerDialogPage)
}

func TestSearchConfirmationDismissedOnContextSwitch(t *testing.T) {
	app, left, _, _ := searchOperationFixture(t, map[string]string{"a": "original"})
	searchActionKey(app, tcell.KeyF8, "")
	checkSearchActionPage(t, app, "formRmdir")
	replacement := model.NewReadOnlyFilesystemSession(fstest.MapFS{"visible": {}})
	if err := app.switchFilesystem(replacement, "/", "/"); err != nil {
		t.Fatal(err)
	}
	checkSearchActionPage(t, app, mainPage)
	searchActionKey(app, tcell.KeyEnter, "")
	checkSearchFile(t, filepath.Join(left, "a"), "original")
	if app.pages.HasPage(fileSearchResultsPage) {
		t.Fatal("detached results remained available")
	}
}
