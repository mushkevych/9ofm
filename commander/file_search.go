package commander

import (
	"fmt"
	"path"
	"strings"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"
)

const (
	fileSearchResultsPage = "fileSearchResults"
	fileSearchFormPage    = "fileSearchForm"
	fileSearchConfirmPage = "fileSearchConfirm"
	fileSearchSortPage    = "fileSearchSort"
)

type fileSearchUI struct {
	results      *view.SearchResults
	session      *controller.SearchSession
	form         *searchForm
	focus        tview.Primitive
	needsRefresh bool
}

type searchForm struct {
	dialog     *view.Dialog
	from       string
	focus      tview.Primitive
	pane       string
	waiting    *filesearch.Query
	validating *controller.SearchSession
}

func isFileSearchPage(name string) bool {
	switch name {
	case fileSearchResultsPage, fileSearchFormPage, fileSearchConfirmPage, fileSearchSortPage:
		return true
	default:
		return false
	}
}

func (app *Application) updateSearchActions() {
	var reopen func()
	if app.fileSearch.results != nil {
		reopen = app.reopenFileSearch
	}
	app.BottomRow.SetSearchActions(app.openFileSearch, reopen)
}

func (app *Application) invalidateFileSearch() {
	if app.fileSearch.results != nil {
		app.BottomRow.DismissModalFor(app.fileSearch.results)
	}
	name, _ := app.pages.GetFrontPage()
	for _, page := range []string{fileSearchFormPage, fileSearchConfirmPage, fileSearchSortPage, fileSearchResultsPage} {
		app.pages.RemovePage(page)
	}
	focus := app.fileSearch.focus
	if app.fileSearch.form != nil && app.fileSearch.form.from == mainPage {
		focus = app.fileSearch.form.focus
	}
	app.fileSearch = fileSearchUI{}
	if isFileSearchPage(name) {
		app.pages.SwitchToPage(mainPage)
		if focus != nil {
			app.tviewApp.SetFocus(focus)
		}
	}
	app.updateSearchActions()
}

func (app *Application) openFileSearch() {
	from, _ := app.pages.GetFrontPage()
	if from != mainPage && from != fileSearchResultsPage {
		return
	}
	query := filesearch.Query{
		Root: app.activeFilePanel.GetPwd(), Pattern: "*", Recursive: true, CaseSensitive: true,
		IncludeFiles: true, IncludeDirectories: true, IncludeHidden: true,
	}
	pane := app.activeFilePanel.Name()
	if from == fileSearchResultsPage && app.fileSearch.session != nil {
		query, pane = app.fileSearch.session.Query, app.fileSearch.session.Pane
	}
	dialog := view.NewDialog(app.theme, app.theme.Content)
	dialog.SetTitle("File Search")
	dialog.SetText("Match names. Enter in either text field starts the search. Esc closes this form.")
	form := dialog.GetForm()
	form.AddInputField("Search in", query.Root, 0, nil, nil)
	form.AddInputField("Name pattern", query.Pattern, 0, nil, nil)
	form.AddDropDownSimple("Match mode", int(query.Mode), nil, "Glob", "Literal", "Regex")
	form.AddCheckBox("Include subdirectories", "", query.Recursive, func(value bool) { query.Recursive = value })
	form.AddCheckBox("Case sensitive", "", query.CaseSensitive, func(value bool) { query.CaseSensitive = value })
	form.AddCheckBox("Include files", "", query.IncludeFiles, func(value bool) { query.IncludeFiles = value })
	form.AddCheckBox("Include directories", "", query.IncludeDirectories, func(value bool) { query.IncludeDirectories = value })
	form.AddCheckBox("Include hidden entries", "", query.IncludeHidden, func(value bool) { query.IncludeHidden = value })
	form.AddCheckBox("Include system and device trees", "", query.IncludeSystemTrees, func(value bool) { query.IncludeSystemTrees = value })
	state := &searchForm{dialog: dialog, from: from, focus: app.tviewApp.GetFocus(), pane: pane}
	app.fileSearch.form = state
	dialog.AddButtons([]string{"Start Search", "Cancel"})
	submit := func() {
		if state.waiting != nil || state.validating != nil {
			return
		}
		query.Root = form.GetFormItem(0).(*tview.InputField).GetText()
		query.Pattern = form.GetFormItem(1).(*tview.InputField).GetText()
		mode, _ := form.GetFormItem(2).(*tview.DropDown).GetCurrentOption()
		query.Mode = filesearch.MatchMode(mode)
		app.submitFileSearch(state, query)
	}
	dialog.SetDoneFunc(func(index int, _ string) {
		if index == 0 {
			submit()
		} else {
			app.closeFileSearchForm(state)
		}
	})
	for i := range 2 {
		form.GetFormItem(i).(*tview.InputField).SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyEnter {
				submit()
				return nil
			}
			return event
		})
	}
	dialog.SetFocus(1)
	app.pages.AddAndSwitchToPage(fileSearchFormPage, dialog, true)
	app.tviewApp.SetFocus(dialog)
}

func (app *Application) closeFileSearchForm(state *searchForm) {
	if app.fileSearch.form != state {
		return
	}
	if state.validating != nil {
		app.searches.Cancel()
	}
	app.fileSearch.form = nil
	app.pages.RemovePage(fileSearchFormPage)
	app.pages.SwitchToPage(state.from)
	app.tviewApp.SetFocus(state.focus)
}

func (app *Application) submitFileSearch(state *searchForm, query filesearch.Query) {
	current := app.searches.Session()
	if current == nil || (current.Status != controller.SearchRunning && current.Status != controller.SearchCancelling) {
		app.validateFileSearch(state, query)
		return
	}
	confirm := view.NewDialog(app.theme, app.theme.Warning)
	confirm.SetTitle("Replace running search?")
	confirm.SetText("Start the new search after the current worker stops.")
	confirm.AddButtons([]string{"Stop and Search", "Keep Searching"})
	confirm.SetFocus(1)
	confirm.SetDoneFunc(func(index int, _ string) {
		app.pages.RemovePage(fileSearchConfirmPage)
		app.pages.SwitchToPage(fileSearchFormPage)
		app.tviewApp.SetFocus(state.dialog)
		if index == 0 {
			state.waiting = &query
			state.dialog.SetText("Cancelling the current search. Waiting for the filesystem.")
			app.searches.Cancel()
			app.refreshFileSearch()
		}
	})
	app.pages.AddAndSwitchToPage(fileSearchConfirmPage, confirm, true)
	app.tviewApp.SetFocus(confirm)
}

func (app *Application) validateFileSearch(state *searchForm, query filesearch.Query) {
	if err := app.searches.Start(app.filesystem, state.pane, query, app.refreshFileSearch); err != nil {
		state.dialog.SetText(tview.Escape(view.SingleLine(err.Error())))
		return
	}
	state.validating = app.searches.Session()
	state.dialog.SetText("Checking search root…")
}

func (app *Application) refreshFileSearch() {
	ui := &app.fileSearch
	if ui.session != nil {
		app.updateResultsSummary()
	}
	state := ui.form
	if state == nil {
		return
	}
	if state.waiting != nil {
		s := app.searches.Session()
		if s == nil || (s.Status != controller.SearchRunning && s.Status != controller.SearchCancelling) {
			query := *state.waiting
			state.waiting = nil
			app.validateFileSearch(state, query)
		}
		return
	}
	if s := state.validating; s != nil {
		switch {
		case s.Report.RootReady:
			if state.from == mainPage {
				ui.focus = state.focus
			}
			ui.session = s
			ui.form = nil
			app.pages.RemovePage(fileSearchFormPage)
			app.installSearchResults()
		case s.Err != nil:
			state.validating = nil
			state.dialog.SetText(tview.Escape(view.SingleLine(s.Err.Error())))
		}
	}
}

func (app *Application) installSearchResults() {
	ui := &app.fileSearch
	ui.needsRefresh = false
	ui.results = view.NewSearchResults(app.theme,
		view.Action{Key: tcell.KeyF2, Label: "F2 Rename", ShortLabel: "F2 Ren", Run: func() { app.searchFileOperation(tcell.KeyF2) }},
		view.Action{Key: tcell.KeyEnter, Label: "Enter Locate", ShortLabel: "Enter Go", Run: app.locateFileSearchResult},
		view.Action{Key: tcell.KeyF3, Label: "F3 View", Run: func() { app.openFileSearchResult(false) }},
		view.Action{Key: tcell.KeyF4, Label: "F4 Edit", Run: func() { app.openFileSearchResult(true) }},
		view.Action{Key: tcell.KeyF5, Label: "F5 Copy", Run: func() { app.searchFileOperation(tcell.KeyF5) }},
		view.Action{Key: tcell.KeyF6, Label: "F6 Move", Run: func() { app.searchFileOperation(tcell.KeyF6) }},
		view.Action{Key: tcell.KeyF8, Label: "F8 Delete", ShortLabel: "F8 Del", Run: func() { app.searchFileOperation(tcell.KeyF8) }},
		view.Action{Key: tcell.KeyF9, Label: "F9 Sort", Run: app.openSearchSort},
		view.Action{Key: tcell.KeyF11, Label: "F11 Search", ShortLabel: "F11 Find", Run: app.openFileSearch},
		view.Action{Key: tcell.KeyEscape, Label: "Esc Cancel / Back", ShortLabel: "Esc", Run: app.cancelOrBackSearch},
		view.Action{Key: tcell.KeyF10, Label: "F10 Back", Run: app.backFromFileSearch},
	)
	app.updateResultsSummary()
	app.pages.AddAndSwitchToPage(fileSearchResultsPage, ui.results, true)
	app.tviewApp.SetFocus(ui.results)
	app.updateSearchActions()
}

func (app *Application) locateFileSearchResult() {
	ui := &app.fileSearch
	result, ok := ui.results.Selected()
	if !ok {
		return
	}
	panel, _ := app.searchFilePanels()
	if err := panel.LocateSearchResult(result); err != nil {
		app.showViewerError("Cannot locate "+view.SingleLine(result.FullPath)+"\n"+err.Error(), ui.results)
		return
	}
	ui.focus = panel.GraphicElement()
	app.backFromFileSearch()
}

func (app *Application) searchFilePanels() (source, target *controller.FilePanelController) {
	if app.fileSearch.session.Pane == app.BetaPanel.Name() {
		return app.BetaPanel, app.AlphaPanel
	}
	return app.AlphaPanel, app.BetaPanel
}

func (app *Application) guardSearchMutation() error {
	s := app.searches.Session()
	if s != nil && (s.Status == controller.SearchRunning || s.Status == controller.SearchCancelling) {
		return fmt.Errorf("wait for the search to finish or cancel it in Search Results before changing files")
	}
	return nil
}

func (app *Application) searchFileOperation(key tcell.Key) {
	ui := &app.fileSearch
	if err := app.guardSearchMutation(); err != nil {
		app.showViewerError(err.Error(), ui.results)
		return
	}
	source, target := app.searchFilePanels()
	err := app.BottomRow.SearchOperation(key, source, target, ui.results.OperationSelection(), ui.results, app.reconcileSearchChanges)
	if err != nil {
		app.showViewerError(err.Error(), ui.results)
	}
}

func (app *Application) reconcileSearchChanges(changes []controller.SearchChange) {
	ui := &app.fileSearch
	s := ui.session
	affected := make(map[string]bool)
	renamed := make(map[string]string)
	var added []filesearch.Result
	rootPrefix := strings.TrimSuffix(path.Clean(s.Query.Root), "/") + "/"
	for _, change := range changes {
		if change.Source != "" {
			affected[change.Source] = true
		}
		for _, removed := range change.Removed {
			affected[removed] = true
		}
		if change.Destination != "" {
			affected[change.Destination] = true
		}
		if change.Renamed != nil {
			result, err := app.filesystem.RevalidateSearchResult(*change.Renamed)
			if err == nil {
				if app.filesystem.MatchesSearchQuery(s.Query, result) {
					added = append(added, result)
					renamed[change.Source] = result.FullPath
				}
				if !result.Info.IsDir() {
					continue
				}
			}
		}
		if strings.HasPrefix(change.Destination, rootPrefix) {
			ui.needsRefresh = true
		}
	}
	retained := make([]filesearch.Result, 0, len(s.Report.Results))
	for _, result := range s.Report.Results {
		if !controller.SearchPathAffected(result.FullPath, affected) {
			retained = append(retained, result)
		}
	}
	s.Report.Results = append(retained, added...)
	s.Report.Matches = len(s.Report.Results)
	ui.results.ReplaceResults(s.Report.Results, renamed)
	app.updateResultsSummary()
}

func (app *Application) openFileSearchResult(editing bool) {
	if result, ok := app.fileSearch.results.Selected(); ok {
		app.openText(result.FullPath, editing, &result)
	}
}

func (app *Application) updateResultsSummary() {
	ui := &app.fileSearch
	s := ui.session
	if ui.results == nil || s == nil {
		return
	}
	context := "Current namespace"
	if app.filesystem.ReadOnly() {
		context = "Read-only 9P"
	}
	if ui.needsRefresh {
		context += " · F11 to refresh changed paths"
	}
	heading := fmt.Sprintf(" %s  |  Pattern: %q  |  Root: %s", context, s.Query.Pattern, s.Query.Root)
	r := s.Report
	end := s.Ended
	if end.IsZero() {
		end = time.Now()
	}
	status := fmt.Sprintf(" %s · %d matches · %d dirs · %d entries · %d errors · %s",
		s.Status, len(r.Results), r.ScannedDirectories, r.ScannedEntries, r.ErrorCount,
		end.Sub(s.Started).Truncate(time.Second))
	if s.Status == controller.SearchCancelling {
		status = fmt.Sprintf(" Cancelling · Waiting for filesystem · %d matches · %d dirs · %d entries · %d errors",
			len(r.Results), r.ScannedDirectories, r.ScannedEntries, r.ErrorCount)
	}
	if r.PolicySkips+r.CycleSkips > 0 {
		status += fmt.Sprintf(" · %d excluded · %d cycles", r.PolicySkips, r.CycleSkips)
	}
	if r.Limit != "" {
		status += " · " + r.Limit + " limit"
	}
	if s.Err != nil && s.Status == controller.SearchFailed {
		status += " · " + s.Err.Error()
	}
	ui.results.SetSummary(heading, status)
	ui.results.UpdateResults(r.Results)
}

func (app *Application) backFromFileSearch() {
	app.pages.HidePage(fileSearchResultsPage)
	app.pages.SwitchToPage(mainPage)
	app.tviewApp.SetFocus(app.fileSearch.focus)
}

func (app *Application) cancelOrBackSearch() {
	s := app.fileSearch.session
	if s != nil && s == app.searches.Session() {
		switch s.Status {
		case controller.SearchRunning, controller.SearchCancelling:
			app.searches.Cancel()
			app.updateResultsSummary()
			return
		}
	}
	app.backFromFileSearch()
}

func (app *Application) reopenFileSearch() {
	if app.fileSearch.results == nil {
		return
	}
	app.fileSearch.focus = app.tviewApp.GetFocus()
	app.pages.SwitchToPage(fileSearchResultsPage)
	app.tviewApp.SetFocus(app.fileSearch.results)
}

func (app *Application) openSearchSort() {
	results := app.fileSearch.results
	dialog := view.NewDialog(app.theme, app.theme.Content)
	dialog.SetTitle("Sort Search Results")
	form := dialog.GetForm()
	form.AddDropDownSimple("Sort by", int(results.SortOrder()), nil,
		"Discovery order", "Name", "Full path", "Size", "Modified time", "Entry type")
	dialog.AddButtons([]string{"Sort", "Cancel"})
	dialog.SetDoneFunc(func(index int, _ string) {
		if index == 0 {
			order, _ := form.GetFormItem(0).(*tview.DropDown).GetCurrentOption()
			results.SetSort(view.SearchSort(order))
		}
		app.pages.RemovePage(fileSearchSortPage)
		app.pages.SwitchToPage(fileSearchResultsPage)
		app.tviewApp.SetFocus(results)
	})
	app.pages.AddAndSwitchToPage(fileSearchSortPage, dialog, true)
	app.tviewApp.SetFocus(dialog)
}
