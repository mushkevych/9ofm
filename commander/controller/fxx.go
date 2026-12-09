package controller

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/fileops"
	log "github.com/sirupsen/logrus"
)

// FxxController dispatches footer actions and manages their dialogs.
type FxxController struct {
	tviewApp          *tview.Application
	pages             *tview.Pages
	name              string
	graphicElement    GraphicElement
	bar               *view.ActionBar
	theme             view.Theme
	modalPage         string
	restoreFocus      tview.Primitive
	operationWorkers  bool
	operationWork     atomic.Pointer[operationWork]
	operationUpdateMu sync.Mutex
	operationShutdown atomic.Bool

	sourceFilePanel *FilePanelController
	targetFilePanel *FilePanelController
	openViewer      func()
	openEditor      func()
	baseActions     []view.Action
	mutationGuard   func() error
}

func NewFxxController(app *tview.Application, pages *tview.Pages) *FxxController {
	c := &FxxController{tviewApp: app, pages: pages, name: "bottom_row", theme: view.ThemeFor(app)}
	var actions []view.Action
	for _, action := range []struct {
		key          tcell.Key
		label, short string
		run          func() error
	}{
		{tcell.KeyF2, "F2 Rename", "F2 Ren", c.F2},
		{tcell.KeyF3, "F3 View", "F3 View", c.viewFile},
		{tcell.KeyF4, "F4 Edit", "F4 Edit", c.editFile},
		{tcell.KeyF5, "F5 Copy", "F5 Copy", c.F5},
		{tcell.KeyF6, "F6 Move", "F6 Move", c.F6},
		{tcell.KeyF7, "F7 Mkdir", "F7 Mk", c.F7},
		{tcell.KeyF8, "F8 RM", "F8 RM", c.F8},
		{tcell.KeyF10, "F10 Exit", "Exit", c.F10},
	} {
		actions = append(actions, view.Action{
			Key: action.key, Label: action.label, ShortLabel: action.short,
			Enabled: func() bool { return !c.BlocksContextChanges() && c.modalPage == "" },
			Run: func() {
				if err := action.run(); err != nil {
					c.showError(err, c.paneFocus())
				}
			},
		})
	}
	c.baseActions = actions
	c.bar = view.NewActionBar(c.theme, actions...)
	c.graphicElement = c.bar
	return c
}

func (c *FxxController) SetSearchActions(search, results func()) {
	actions := append([]view.Action(nil), c.baseActions...)
	if results != nil {
		back := len(actions) - 1
		actions = append(actions, actions[back])
		actions[back] = view.Action{Key: tcell.KeyF9, Label: "F9 Results", ShortLabel: "F9 Res", Run: results,
			Enabled: func() bool { return !c.BlocksContextChanges() && c.modalPage == "" }}
	}
	actions = append(actions, view.Action{Key: tcell.KeyF11, Label: "F11 Search", ShortLabel: "F11 Srch", Run: search,
		Enabled: func() bool { return !c.BlocksContextChanges() && c.modalPage == "" }})
	c.bar.SetActions(actions...)
}

func (c *FxxController) viewFile() error {
	if c.openViewer != nil {
		c.openViewer()
	}
	return nil
}

func (c *FxxController) editFile() error {
	if c.openEditor != nil {
		c.openEditor()
	}
	return nil
}

// HandleKey routes footer shortcuts and guards an open file-operation dialog.
func (c *FxxController) HandleKey(key tcell.Key) bool {
	if c.operationShutdown.Load() {
		return true
	}
	if c.OperationActive() {
		switch key {
		case tcell.KeyEscape, tcell.KeyCtrlC:
			c.cancelOperation()
			return true
		default:
			return key >= tcell.KeyF1 && key <= tcell.KeyF12
		}
	}
	if c.modalPage != "" {
		switch key {
		case tcell.KeyEscape:
			c.closeModal()
			return true
		case tcell.KeyCtrlC:
			return true
		default:
			return key >= tcell.KeyF1 && key <= tcell.KeyF12
		}
	}
	return c.bar.HandleKey(key)
}

func (c *FxxController) SetFileActions(view, edit func()) {
	c.openViewer = view
	c.openEditor = edit
}

func (c *FxxController) Name() string {
	return c.name
}

// SetFilePanels sets the source and destination panes for file commands.
func (c *FxxController) SetFilePanels(activeFilePanel, targetFilePanel *FilePanelController) {
	c.sourceFilePanel = activeFilePanel
	c.targetFilePanel = targetFilePanel
}

func (c *FxxController) Update() error {
	return nil
}

func (c *FxxController) Render() error {
	log.Tracef("controller.Render() %s", c.Name())

	return nil
}

func (c *FxxController) IsVisible() bool {
	return c != nil
}

// SetVisible satisfies Renderer. Footer visibility is managed by the layout.
func (c *FxxController) SetVisible(visible bool) error {
	return nil
}

func (c *FxxController) GraphicElement() GraphicElement {
	return c.graphicElement
}

type fileOperation struct {
	stat                           func(string) (os.FileInfo, error)
	source, target                 *FilePanelController
	sourceRevision, targetRevision uint64
	path                           string
	info                           os.FileInfo
	focus                          tview.Primitive
	after                          func(destination string, result fileops.Result, err error)
}

func (c *FxxController) SetMutationGuard(guard func() error) {
	c.mutationGuard = guard
}

func (c *FxxController) captureFileOperation(selectEntry bool) (fileOperation, error) {
	if c.mutationGuard != nil {
		if err := c.mutationGuard(); err != nil {
			return fileOperation{}, err
		}
	}
	source, target := c.sourceFilePanel, c.targetFilePanel
	if source == nil || target == nil {
		return fileOperation{}, fmt.Errorf("no active file pane")
	}
	if source.ReadOnly() || target.ReadOnly() {
		return fileOperation{}, fmt.Errorf("the selected filesystem is read-only")
	}
	path := source.GetPwd()
	var node *model.FileNode
	if selectEntry {
		node = source.GetSelectedFileNode()
		if node == nil {
			return fileOperation{}, fmt.Errorf("select a file or directory")
		}
		if node.AbsPath() == path {
			return fileOperation{}, fmt.Errorf("select an entry other than the parent navigation row")
		}
		path = node.AbsPath()
	}
	stat := os.Lstat
	if !selectEntry {
		stat = os.Stat
	}
	info, err := stat(path)
	if err != nil {
		return fileOperation{}, fmt.Errorf("check operation source: %w", err)
	}
	if node != nil && !node.Data.FileInfo.SameEntry(info) {
		return fileOperation{}, errors.Join(
			fmt.Errorf("the selected entry %q changed since the pane was loaded. Review the entry before retrying", path),
			source.RefreshKeepingSelection(),
		)
	}
	if !selectEntry && !info.IsDir() {
		return fileOperation{}, fmt.Errorf("the active pane path %q is no longer a directory", path)
	}
	return fileOperation{
		source: source, target: target, sourceRevision: source.filesystemRevision,
		targetRevision: target.filesystemRevision, path: path, info: info, stat: stat,
	}, nil
}

func (op fileOperation) restoreFocus() tview.Primitive {
	if op.focus != nil {
		return op.focus
	}
	return op.source.GraphicElement()
}

func (op fileOperation) validateContext() error {
	if op.source.ReadOnly() || op.target.ReadOnly() ||
		op.source.filesystemRevision != op.sourceRevision || op.target.filesystemRevision != op.targetRevision {
		return fmt.Errorf("the filesystem context changed while confirming the operation")
	}
	return nil
}

func (op fileOperation) validateLocalSource() error {
	current, err := op.stat(op.path)
	if err != nil {
		return fmt.Errorf("recheck operation source: %w", err)
	}
	if !os.SameFile(op.info, current) {
		return fmt.Errorf("the operation source %q has been replaced", op.path)
	}
	return nil
}

func (c *FxxController) confirmFileOperation(formID string, modal *view.Dialog, op fileOperation, apply func() error, replace ...func() error) {
	focus := op.restoreFocus()
	modal.AddButtons([]string{"OK", "Cancel"})
	if formID == "formReplace" || formID == "formRmdir" {
		modal.SetFocus(modal.GetForm().GetFormItemCount() + 1)
	}
	if len(replace) > 0 {
		modal.AddButtons([]string{"Replace…"})
	}
	modal.SetDoneFunc(func(_ int, label string) {
		c.closeModal()
		switch label {
		case "Replace…":
			if err := op.validateContext(); err != nil {
				c.showError(err, focus)
			} else if err := replace[0](); err != nil {
				c.showError(err, focus)
			}
			return
		case "OK":
		default:
			return
		}
		err := op.validateContext()
		if err == nil {
			err = apply()
		}
		if err != nil {
			c.showError(err, focus)
		}
	})
	c.showModalForm(formID, modal, focus)
}

// ignoreInput keeps the captured path in the Remove prompt read-only.
func ignoreInput(text string, ch rune) bool {
	return false
}

func operationDestination(directory, value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("enter a destination path")
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), nil
	}
	return filepath.Join(directory, value), nil
}

func (op fileOperation) request(destination string) fileops.Request {
	return fileops.Request{Source: op.path, Destination: destination, ExpectedSource: op.info}
}

func (op fileOperation) refreshAffected() error {
	return errors.Join(op.source.Refresh(), op.target.Refresh())
}

func (c *FxxController) F2() error {
	op, err := c.captureFileOperation(true)
	if err != nil {
		return err
	}
	c.renameFile(op)
	return nil
}

func (c *FxxController) renameFile(op fileOperation) {
	label := "Rename :"
	name := filepath.Base(op.path)
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetTitle("Rename: " + tview.Escape(view.SingleLine(name)))
	if op.focus != nil {
		modal.SetText(tview.Escape(fmt.Sprintf("Current namespace\nFrom %q", op.path)))
	}
	modal.GetForm().AddInputField(label, name, 20, nil, nil)
	destination := modal.GetForm().GetFormItemByLabel(label).(*tview.InputField)
	c.confirmFileOperation("formRename", modal, op, func() error {
		target, err := operationDestination(filepath.Dir(op.path), destination.GetText())
		if err != nil {
			return err
		}
		result, err := fileops.Rename(context.Background(), op.request(target))
		if op.after != nil {
			return op.refreshResult(target, result, err)
		}
		if !result.Changed {
			return err
		}
		return errors.Join(err, op.refreshAffected())
	})
}

func (c *FxxController) F5() error {
	return c.sendFileOperation("formCopy", "Copy", fileops.Copy)
}

func (c *FxxController) F6() error {
	return c.sendFileOperation("formMove", "Move", fileops.Move)
}

func (c *FxxController) sendFileOperation(formID, action string, apply func(context.Context, fileops.Request) (fileops.Result, error)) error {
	op, err := c.captureFileOperation(true)
	if err != nil {
		return err
	}
	c.transferFile(op, formID, action, apply)
	return nil
}

func (c *FxxController) transferFile(op fileOperation, formID, action string, apply func(context.Context, fileops.Request) (fileops.Result, error)) {
	name := filepath.Base(op.path)
	directory := op.target.GetPwd()
	label := action + " to"
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetTitle(action + ": " + tview.Escape(view.SingleLine(name)))
	if op.focus != nil {
		modal.SetText(tview.Escape(fmt.Sprintf("Current namespace\nFrom %q", op.path)))
	}
	modal.GetForm().AddInputField(label, filepath.Join(directory, name), 20, nil, nil)
	destination := modal.GetForm().GetFormItemByLabel(label).(*tview.InputField)
	run := func() error {
		target, err := operationDestination(directory, destination.GetText())
		if err != nil {
			return err
		}
		request := op.request(target)
		return c.runOperation(action, target, op, func(ctx context.Context) (fileops.Result, error) {
			return apply(ctx, request)
		})
	}
	if formID == "formMove" {
		c.confirmFileOperation(formID, modal, op, run, func() error {
			target, err := operationDestination(directory, destination.GetText())
			if err != nil {
				return err
			}
			return c.confirmReplace(op, target)
		})
	} else {
		c.confirmFileOperation(formID, modal, op, run)
	}
}

func (c *FxxController) confirmReplace(op fileOperation, target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		return fmt.Errorf("inspect existing replacement destination: %w", err)
	}
	if !op.info.Mode().IsRegular() || !info.Mode().IsRegular() || os.SameFile(op.info, info) {
		return fmt.Errorf("replacement requires two distinct regular files")
	}
	modal := view.NewDialog(c.theme, c.theme.Error)
	modal.SetTitle("Confirm Replace")
	modal.SetText(tview.Escape(fmt.Sprintf(
		"Move %q to %q and replace the existing file? Replacement uses a backup and is not atomic.", op.path, target)))
	c.confirmFileOperation("formReplace", modal, op, func() error {
		directory, err := fileops.RecoveryDirectory()
		if err != nil {
			return err
		}
		request := fileops.ReplaceRequest{Request: op.request(target), ExpectedDestination: info, JournalDirectory: directory}
		return c.runOperation("Replace", target, op, func(ctx context.Context) (fileops.Result, error) {
			return fileops.Replace(ctx, request)
		})
	})
	return nil
}

func (c *FxxController) F7() error {
	op, err := c.captureFileOperation(false)
	if err != nil {
		return err
	}
	label := "New directory name:"
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetTitle("Create Folder")
	modal.GetForm().AddInputField(label, "", 20, nil, nil)
	c.confirmFileOperation("formMkdir", modal, op, func() error {
		if err := op.validateLocalSource(); err != nil {
			return err
		}
		name := modal.GetForm().GetFormItemByLabel(label).(*tview.InputField).GetText()
		target := op.path + string(os.PathSeparator) + name
		if err := os.Mkdir(target, 0755); err != nil {
			return err
		}
		return op.source.Refresh()
	})
	return nil
}

func (c *FxxController) F8() error {
	op, err := c.captureFileOperation(true)
	if err != nil {
		return err
	}
	c.removeFile(op)
	return nil
}

func (c *FxxController) removeFile(op fileOperation) {
	label := "Remove path"
	modal := view.NewDialog(c.theme, c.theme.Error)
	modal.SetTitle("Confirm Remove")
	modal.GetForm().AddInputField(label, op.path, 20, ignoreInput, nil)
	c.confirmFileOperation("formRmdir", modal, op, func() error {
		result, err := fileops.Remove(context.Background(), op.path, op.info)
		if op.after != nil {
			return op.refreshResult("", result, err)
		}
		if err != nil {
			return err
		}
		return op.source.Refresh()
	})
}

func (c *FxxController) F10() error {
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetText("Do you want to quit the application?")
	modal.AddButtons([]string{"Quit", "Cancel"})
	modal.SetFocus(1)
	modal.SetDoneFunc(func(_ int, label string) {
		c.closeModal()
		if label == "Quit" {
			c.tviewApp.Stop()
		}
	})
	c.showModalForm("formQuit", modal, c.paneFocus())
	return nil
}

func (c *FxxController) paneFocus() tview.Primitive {
	if c.sourceFilePanel != nil {
		return c.sourceFilePanel.GraphicElement()
	}
	return c.tviewApp.GetFocus()
}

func (c *FxxController) showError(err error, focus tview.Primitive) {
	modal := view.NewDialog(c.theme, c.theme.Error)
	modal.SetTitle("File operation error")
	modal.SetText(tview.Escape(err.Error()))
	modal.AddButtons([]string{"OK"})
	modal.SetDoneFunc(func(int, string) { c.closeModal() })
	c.showModalForm("fileOperationError", modal, focus)
}

// DismissModalFor closes a pending dialog owned by an invalidated view.
func (c *FxxController) DismissModalFor(focus tview.Primitive) {
	if c.restoreFocus == focus && c.modalPage != "" && !c.OperationActive() {
		c.closeModal()
	}
}

func (c *FxxController) closeModal() {
	page, focus := c.modalPage, c.restoreFocus
	c.modalPage, c.restoreFocus = "", nil
	c.pages.RemovePage(page)
	c.tviewApp.SetFocus(focus)
}

func (c *FxxController) showModalForm(formID string, form *view.Dialog, focus tview.Primitive) {
	c.modalPage, c.restoreFocus = formID, focus
	c.pages.AddPage(formID, form, true, true)
	c.tviewApp.SetFocus(form)
}
