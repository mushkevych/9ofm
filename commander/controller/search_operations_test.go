package controller

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/fileops"
	"github.com/mushkevych/9ofm/filesearch"
)

func TestSearchBatchCopyRetainsRecoveryBeyondErrorPreview(t *testing.T) {
	results, requests := searchBatchTestEntries(t, 5)
	stage := requests[3].Destination + ".stage"
	child := filepath.Join(stage, "child")
	changes, err := runSearchBatch(context.Background(), tcell.KeyF5, results, requests,
		func(result filesearch.Result) error {
			if result.FullPath == requests[0].Source {
				return fs.ErrNotExist
			}
			return nil
		}, func(_ context.Context, req fileops.Request) (fileops.Result, error) {
			switch req.Source {
			case requests[1].Source, requests[2].Source:
				return fileops.Result{}, fs.ErrExist
			case requests[3].Source:
				return fileops.Result{Retained: []string{stage, child}}, errors.New("cleanup failed")
			case requests[4].Source:
				return fileops.Result{Changed: true}, nil
			default:
				t.Fatalf("applied an operation to an invalid source %q", req.Source)
				return fileops.Result{}, nil
			}
		})
	var recovery *searchBatchRecoveryError
	if !errors.As(err, &recovery) || !errors.Is(err, fs.ErrNotExist) || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("copy batch error = %v", err)
	}
	preview := err.Error()
	for _, req := range requests[:3] {
		if !strings.Contains(preview, req.Source) {
			t.Fatalf("preview omitted failure for %q: %s", req.Source, preview)
		}
	}
	if strings.Contains(preview, "cleanup failed") || !strings.Contains(preview, "1 more entry failed") {
		t.Fatalf("expected a capped preview, got %q", preview)
	}
	if len(recovery.entries) != 1 {
		t.Fatalf("recovery entries = %+v", recovery.entries)
	}
	entry := recovery.entries[0]
	if entry.source != requests[3].Source || entry.destination != requests[3].Destination ||
		!slices.Equal(entry.retained, []string{stage, child}) {
		t.Fatalf("recovery entry = %+v", entry)
	}
	if len(changes) != 2 || changes[0].Destination != requests[3].Destination || changes[1].Destination != requests[4].Destination {
		t.Fatalf("changes = %+v", changes)
	}
}

func TestSearchBatchMovePreservesRecoveryOnCancellation(t *testing.T) {
	results, requests := searchBatchTestEntries(t, 5)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stage := requests[1].Destination + ".stage"
	changes, err := runSearchBatch(ctx, tcell.KeyF6, results, requests,
		func(result filesearch.Result) error {
			if result.FullPath == requests[4].Source {
				t.Fatal("validated an entry after cancellation")
			}
			return nil
		}, func(_ context.Context, req fileops.Request) (fileops.Result, error) {
			switch req.Source {
			case requests[0].Source:
				return fileops.Result{Changed: true, Published: true}, nil
			case requests[1].Source:
				return fileops.Result{Retained: []string{stage}}, errors.New("staged publication could not be verified")
			case requests[2].Source:
				return fileops.Result{Changed: true}, errors.New("native rename could not be verified")
			case requests[3].Source:
				cancel()
				return fileops.Result{Changed: true, Published: true}, ctx.Err()
			default:
				t.Fatalf("applied an operation to %q after cancellation", req.Source)
				return fileops.Result{}, nil
			}
		})
	var recovery *searchBatchRecoveryError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &recovery) {
		t.Fatalf("move batch error = %v", err)
	}
	if len(recovery.entries) != 3 || len(changes) != 4 {
		t.Fatalf("recovery entries = %+v, changes = %+v", recovery.entries, changes)
	}
	for i, entry := range recovery.entries {
		if req := requests[i+1]; entry.source != req.Source || entry.destination != req.Destination {
			t.Fatalf("recovery entry %d = %+v, want endpoints %+v", i, entry, req)
		}
	}
	if !slices.Equal(recovery.entries[0].retained, []string{stage}) ||
		len(recovery.entries[1].retained) != 0 || len(recovery.entries[2].retained) != 0 {
		t.Fatalf("retained paths = %+v", recovery.entries)
	}
}

func searchBatchTestEntries(t *testing.T, count int) ([]filesearch.Result, []fileops.Request) {
	t.Helper()
	root := t.TempDir()
	var results []filesearch.Result
	var requests []fileops.Request
	for i := range count {
		name := fmt.Sprintf("entry-%d", i)
		source := filepath.Join(root, "source", name)
		results = append(results, filesearch.Result{FullPath: source})
		requests = append(requests, fileops.Request{Source: source, Destination: filepath.Join(root, "destination", name)})
	}
	return results, requests
}

func TestSearchBatchRecoveryDialogScrollsAndRestoresFocus(t *testing.T) {
	for _, width := range []int{80, 40} {
		t.Run(fmt.Sprintf("%d columns", width), func(t *testing.T) {
			testSearchBatchRecoveryDialog(t, width)
		})
	}
}

func testSearchBatchRecoveryDialog(t *testing.T, width int) {
	t.Helper()
	const height = 36
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(width), Y: height}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	app, pages := tview.NewApplication(), tview.NewPages()
	commands := NewFxxController(app, pages)
	results := view.NewSearchResults(view.Graphite(16))
	pages.AddPage("results", results, true, true)
	app.SetRoot(pages, true)
	app.SetFocus(results)
	pages.SetRect(0, 0, width, height)

	const last = "[red]-last-path"
	long := "/staging/" + strings.Repeat("long-directory/", 235) + last
	recovery := &searchBatchRecoveryError{
		err: errors.New(strings.Repeat("copy error\n", 40)),
		entries: []searchBatchRecoveryEntry{
			{source: "/from/first", destination: "/to/first", retained: []string{"/staging/first\nline"}},
			{source: "/from/last", destination: "/to/last", retained: []string{long}},
		},
	}
	commands.showError(errors.Join(recovery, errors.New("refresh failed")), results)
	press := func(key tcell.Key) {
		t.Helper()
		if !commands.HandleKey(key) {
			app.GetFocus().InputHandler()(tcell.NewEventKey(key, "", tcell.ModNone), app.SetFocus)
		}
	}
	draw := func(front tview.Primitive) string {
		t.Helper()
		screen.Clear()
		front.SetRect(0, 0, width, height)
		front.Draw(screen)
		var text strings.Builder
		for y := range height {
			for x := range width {
				cell, _, _ := screen.Get(x, y)
				text.WriteString(cell)
			}
			text.WriteByte('\n')
		}
		return text.String()
	}
	page, summary := pages.GetFrontPage()
	if page != "fileOperationError" || !strings.Contains(draw(summary), "Entries to inspect: 2") {
		t.Fatalf("missing recovery count in %s", page)
	}
	press(tcell.KeyEnter)
	page, details := pages.GetFrontPage()
	if page != "fileOperationRecovery" || app.GetFocus() != details {
		t.Fatalf("Recovery details did not receive focus, front page = %q", page)
	}
	start := draw(details)
	if !strings.Contains(start, `/staging/first\nline`) || strings.Contains(start, last) {
		t.Fatal("first screen should show the escaped first path and require scrolling to reach the last path")
	}
	press(tcell.KeyPgDn)
	if next := draw(details); next == start || strings.Contains(next, "/from/first") {
		t.Fatal("Page Down did not scroll the recovery details")
	}
	press(tcell.KeyEnd)
	end := draw(details)
	var visiblePath strings.Builder
	for row := range strings.SplitSeq(end, "\n") {
		visiblePath.WriteString(strings.Trim(row, "║▒█ "))
	}
	if !strings.Contains(visiblePath.String(), last) {
		t.Fatalf("last path was clipped or interpreted as markup:\n%s", end)
	}
	press(tcell.KeyEscape)
	page, summary = pages.GetFrontPage()
	modal, ok := summary.(*view.Dialog)
	if page != "fileOperationError" || !ok || app.GetFocus() != modal.GetForm().GetButton(0) {
		t.Fatalf("Esc from details returned to %q without restoring summary focus", page)
	}
	press(tcell.KeyEscape)
	if page, _ := pages.GetFrontPage(); page != "results" || app.GetFocus() != results {
		t.Fatalf("Esc from summary returned to %q without restoring Search Results focus", page)
	}
}
