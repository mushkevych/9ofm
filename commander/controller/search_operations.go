package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/fileops"
	"github.com/mushkevych/9ofm/filesearch"
)

// SearchChange lists paths affected by a completed or partially completed operation.
type SearchChange struct {
	Source, Destination string
	Renamed             *filesearch.Result
	Removed             []string
}

type searchBatchRecoveryEntry struct {
	source, destination string
	retained            []string
}

type searchBatchRecoveryError struct {
	err     error
	entries []searchBatchRecoveryEntry
}

func (e *searchBatchRecoveryError) Error() string { return e.err.Error() }
func (e *searchBatchRecoveryError) Unwrap() error { return e.err }

func (e *searchBatchRecoveryError) details() string {
	var text strings.Builder
	text.WriteString("Inspect these paths in the original namespace before retrying.\n")
	for _, entry := range e.entries {
		fmt.Fprintf(&text, "\nSource  %q\nDestination  %q\n", entry.source, entry.destination)
		for _, path := range entry.retained {
			fmt.Fprintf(&text, "Retained path  %q\n", path)
		}
	}
	return text.String()
}

// SearchOperation uses the commander dialogs and engine with explicit sources.
func (c *FxxController) SearchOperation(key tcell.Key, source, target *FilePanelController,
	results []filesearch.Result, focus tview.Primitive, changed func([]SearchChange)) error {
	if c.BlocksContextChanges() || c.modalPage != "" || len(results) == 0 {
		return nil
	}
	switch key {
	case tcell.KeyF2, tcell.KeyF5, tcell.KeyF6, tcell.KeyF8:
	default:
		return fmt.Errorf("unsupported search file action")
	}
	if source == nil || target == nil || source.ReadOnly() || target.ReadOnly() || source.filesystem.ContextID() != target.filesystem.ContextID() {
		return fmt.Errorf("file operations require the same writable filesystem context")
	}
	for _, result := range results {
		if result.ContextID != source.filesystem.ContextID() {
			return fmt.Errorf("search result filesystem has been detached")
		}
	}
	if key == tcell.KeyF2 && len(results) != 1 {
		return fmt.Errorf("mark one result to rename, or clear the marks and use the current row")
	}
	if key == tcell.KeyF5 || key == tcell.KeyF6 {
		results = withoutSelectedDescendants(results)
	}
	if key == tcell.KeyF8 {
		// Remove keeps the commander's non-recursive semantics. Explicitly
		// selected children can be removed before their selected parents.
		slices.SortStableFunc(results, func(a, b filesearch.Result) int {
			return cmp.Compare(len(b.FullPath), len(a.FullPath))
		})
	}
	first := results[0]
	op := fileOperation{
		source: source, target: target, sourceRevision: source.filesystemRevision,
		targetRevision: target.filesystemRevision, path: first.FullPath, info: first.Info,
		focus: focus,
	}
	if len(results) == 1 {
		if err := source.filesystem.ValidateSearchResult(first); err != nil {
			return err
		}
		op.after = func(destination string, result fileops.Result, err error) {
			if change, ok := searchChange(key, first, destination, result, err); ok {
				changed([]SearchChange{change})
			}
		}
		switch key {
		case tcell.KeyF2:
			c.renameFile(op)
		case tcell.KeyF5:
			c.transferFile(op, "formCopy", "Copy", fileops.Copy)
		case tcell.KeyF6:
			c.transferFile(op, "formMove", "Move", fileops.Move)
		case tcell.KeyF8:
			c.removeFile(op)
		}
		return nil
	}
	c.confirmSearchBatch(key, op, results, changed)
	return nil
}

func withoutSelectedDescendants(results []filesearch.Result) []filesearch.Result {
	directories := make(map[string]bool)
	for _, result := range results {
		if result.Info.IsDir() {
			directories[result.FullPath] = true
		}
	}
	return slices.DeleteFunc(results, func(result filesearch.Result) bool {
		return SearchPathAffected(filepath.Dir(result.FullPath), directories)
	})
}

func (c *FxxController) confirmSearchBatch(key tcell.Key, op fileOperation, results []filesearch.Result,
	changed func([]SearchChange)) {
	action, apply := "Remove", func(ctx context.Context, req fileops.Request) (fileops.Result, error) {
		return fileops.Remove(ctx, req.Source, req.ExpectedSource)
	}
	switch key {
	case tcell.KeyF5:
		action, apply = "Copy", fileops.Copy
	case tcell.KeyF6:
		action, apply = "Move", fileops.Move
	}
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetTitle(fmt.Sprintf("%s %d search results", action, len(results)))
	destination := op.target.GetPwd()
	var field *tview.InputField
	text := fmt.Sprintf("Current namespace\n%d entries from Search Results", len(results))
	formID := "formSearchTransfer"
	if key == tcell.KeyF8 {
		formID = "formRmdir"
		text += "\nOnly files and empty directories can be removed."
	} else {
		modal.GetForm().AddInputField("Destination directory", destination, 20, nil, nil)
		field = modal.GetForm().GetFormItem(0).(*tview.InputField)
		text += "\nExisting destination entries are kept."
	}
	// Show sample sources while keeping the action buttons visible on small terminals.
	for _, result := range results[:min(3, len(results))] {
		text += fmt.Sprintf("\n%q", result.FullPath)
	}
	if len(results) > 3 {
		text += fmt.Sprintf("\n…and %d more", len(results)-3)
	}
	modal.SetText(tview.Escape(text))
	c.confirmFileOperation(formID, modal, op, func() error {
		var requests []fileops.Request
		if field != nil {
			dir, err := operationDestination(destination, field.GetText())
			if err != nil {
				return err
			}
			destination = dir
		} else {
			destination = ""
		}
		targets := make(map[string]string)
		for _, result := range results {
			target := ""
			if destination != "" {
				target = filepath.Join(destination, filepath.Base(result.FullPath))
				if previous, exists := targets[target]; exists {
					return fmt.Errorf("%q and %q map to the same destination %q: %w",
						previous, result.FullPath, target, fs.ErrExist)
				}
				targets[target] = result.FullPath
			}
			requests = append(requests, fileops.Request{
				Source: result.FullPath, Destination: target, ExpectedSource: result.Info,
			})
		}

		var changes []SearchChange
		op.after = func(_ string, _ fileops.Result, _ error) {
			if len(changes) != 0 {
				changed(changes)
			}
		}
		op.path = fmt.Sprintf("%d search results", len(results))
		filesystem := op.source.filesystem
		return c.runOperation(action, destination, op, func(ctx context.Context) (fileops.Result, error) {
			var err error
			changes, err = runSearchBatch(ctx, key, results, requests, filesystem.ValidateSearchResult, apply)
			return fileops.Result{Changed: len(changes) > 0}, err
		})
	})
}

func runSearchBatch(ctx context.Context, key tcell.Key, results []filesearch.Result, requests []fileops.Request,
	validate func(filesearch.Result) error, apply func(context.Context, fileops.Request) (fileops.Result, error)) ([]SearchChange, error) {
	var changes []SearchChange
	var recovery []searchBatchRecoveryEntry
	var failures []error
	var failed int
	for i, request := range requests {
		if ctx.Err() != nil {
			break
		}
		result, err := fileops.Result{}, validate(results[i])
		if err == nil {
			result, err = apply(ctx, request)
		}
		if change, ok := searchChange(key, results[i], request.Destination, result, err); ok {
			changes = append(changes, change)
		}
		if err == nil {
			continue
		}
		if len(result.Retained) != 0 || key == tcell.KeyF6 && (result.Changed || result.Published) {
			recovery = append(recovery, searchBatchRecoveryEntry{request.Source, request.Destination, result.Retained})
		}
		failed++
		if len(failures) < 3 {
			failures = append(failures, fmt.Errorf("%s: %w", view.SingleLine(request.Source), err))
		}
	}
	switch more := failed - len(failures); {
	case more == 1:
		failures = append(failures, errors.New("1 more entry failed"))
	case more > 1:
		failures = append(failures, fmt.Errorf("%d more entries failed", more))
	}
	err := errors.Join(append(failures, ctx.Err())...)
	if len(recovery) != 0 {
		err = &searchBatchRecoveryError{err: err, entries: recovery}
	}
	return changes, err
}

func searchChange(key tcell.Key, source filesearch.Result, destination string, result fileops.Result, err error) (SearchChange, bool) {
	if !result.Changed && len(result.Retained) == 0 {
		return SearchChange{}, false
	}
	change := SearchChange{Destination: destination}
	if key != tcell.KeyF5 {
		switch {
		case err == nil:
			change.Source = source.FullPath
		default:
			current, statErr := os.Lstat(source.FullPath)
			if os.IsNotExist(statErr) || (statErr == nil && !source.MatchesSnapshot(current)) {
				change.Source = source.FullPath
			} else {
				change.Removed = result.Removed
			}
		}
	}
	if key == tcell.KeyF2 && err == nil {
		renamed := source
		renamed.FullPath = destination
		change.Renamed = &renamed
	}
	return change, true
}

// SearchPathAffected reports whether an operation touched a path or an ancestor.
func SearchPathAffected(path string, paths map[string]bool) bool {
	for {
		if paths[path] {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}
