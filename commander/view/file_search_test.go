package view

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/filesearch"
)

func searchResult(t *testing.T, name string, size int, modified int64, mode fs.FileMode) filesearch.Result {
	t.Helper()
	tree := fstest.MapFS{"entry": {Data: make([]byte, size), ModTime: time.Unix(modified, 0), Mode: mode}}
	info, err := fs.Stat(tree, "entry")
	if err != nil {
		t.Fatal(err)
	}
	return filesearch.Result{ContextID: 1, FullPath: name, Info: info}
}

func TestSearchResultsSortKeepsSelectionAcrossBatches(t *testing.T) {
	page := NewSearchResults(Graphite(16))
	page.SetRect(0, 0, 80, 36)
	initial := []filesearch.Result{
		searchResult(t, "/a/z", 10, 50, 0),
		searchResult(t, "/b/dup", 20, 40, 0),
		searchResult(t, "/a/dup", 20, 30, 0),
		searchResult(t, "/d", 0, 20, fs.ModeDir),
	}
	page.UpdateResults(initial)
	page.move(1)
	assertSelected := func() {
		t.Helper()
		result, ok := page.Selected()
		if !ok || result.FullPath != "/b/dup" {
			t.Fatalf("selection changed after sorting or updating: %+v", result)
		}
	}
	for _, order := range []SearchSort{SearchBasename, SearchPath, SearchSize, SearchModified, SearchType} {
		page.SetSort(order)
		assertSelected()
		for i := 1; i < len(page.order); i++ {
			if page.compare(page.order[i-1], page.order[i]) >= 0 {
				t.Fatalf("invalid order for %d: %v", order, page.order)
			}
		}
	}
	page.SetSort(SearchSize)
	page.UpdateResults(append(initial, searchResult(t, "/z/a", 1, 10, 0), searchResult(t, "/c/dup", 20, 60, 0)))
	assertSelected()
	page.SetRect(0, 0, 120, 48)
	assertSelected()
	page.SetSort(SearchBasename)
	if first := page.results[page.order[2]].FullPath; first != "/a/dup" {
		t.Fatalf("first duplicate after tie-break = %s", first)
	}
}

func TestSearchResultsDrawAndScroll(t *testing.T) {
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 120, Y: 48})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	theme := Graphite(16)
	page := NewSearchResults(theme, Action{Key: tcell.KeyF10, Label: "F10 Back", Run: func() {}})
	page.SetSummary("Root: /", "Completed")
	path := "/" + strings.Repeat("界", 63) + "\x1b\t-tail"
	results := []filesearch.Result{searchResult(t, path, 10, 0, 0)}
	for i := range 100 {
		results = append(results, searchResult(t, fmt.Sprintf("/%03d", i), 0, 0, 0))
	}
	page.UpdateResults(results)
	for _, size := range [][2]int{{80, 36}, {120, 48}} {
		page.SetRect(0, 0, size[0], size[1])
		page.Draw(screen)
		for x := range size[0] {
			_, style, _ := screen.Get(x, size[1]-1)
			if style.GetBackground() != theme.Footer.GetBackground() || style.GetForeground() != theme.Footer.GetForeground() {
				t.Fatalf("footer lost Graphite contrast at %d × %d, column %d", size[0], size[1], x)
			}
		}
	}
	for range 30 {
		page.InputHandler()(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), nil)
	}
	page.Draw(screen)
	if page.horizontal == 0 || !strings.HasSuffix(scrollSearchPath(path, page.horizontal), "  -tail") {
		t.Fatal("could not scroll to the sanitized end of the path")
	}
	if result, _ := page.Selected(); result.FullPath != path {
		t.Fatalf("rendering changed the path: %q", result.FullPath)
	}
	mouse := tcell.NewEventMouse(5, searchRowsStart+1, tcell.ButtonNone, tcell.ModNone)
	consumed, _ := page.MouseHandler()(tview.MouseScrollDown, mouse, func(tview.Primitive) {})
	if !consumed || page.cursor != 3 || page.horizontal != 0 {
		t.Fatal("mouse scrolling did not move the cursor and reset the path offset")
	}
}
