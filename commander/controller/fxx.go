package controller

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	log "github.com/sirupsen/logrus"
)

// FxxController defines the bottom UI row with F1-F12 functional keys, and related properties and functions
type FxxController struct {
	tviewApp       *tview.Application
	pages          *tview.Pages
	name           string
	graphicElement GraphicElement
	actions        map[tcell.Key]func() error
	modalPage      string
	restoreFocus   tview.Primitive

	sourceFilePanel *FilePanelController
	targetFilePanel *FilePanelController
	openViewer      func()
	openEditor      func()
}

func NewFxxController(app *tview.Application, pages *tview.Pages) *FxxController {
	c := &FxxController{tviewApp: app, pages: pages, name: "bottom_row"}
	flex := tview.NewFlex()
	c.actions = make(map[tcell.Key]func() error)
	for _, action := range []struct {
		key   tcell.Key
		label string
		run   func() error
	}{
		{tcell.KeyF2, "F2: RENAME", c.F2},
		{tcell.KeyF3, "F3: VIEW", c.viewFile},
		{tcell.KeyF4, "F4: EDIT", c.editFile},
		{tcell.KeyF5, "F5: COPY", c.F5},
		{tcell.KeyF6, "F6: MOVE", c.F6},
		{tcell.KeyF7, "F7: MKDIR", c.F7},
		{tcell.KeyF8, "F8: RM", c.F8},
		{tcell.KeyF9, "F9: OFF", nil},
		{tcell.KeyF10, "F10: EXIT", c.F10},
	} {
		if action.run == nil {
			label := tview.NewTextView()
			label.SetText(action.label)
			label.SetTextAlign(tview.AlignCenter)
			label.SetTextColor(tcell.ColorGray)
			flex.AddItem(label, 0, 1, false)
			continue
		}
		c.actions[action.key] = action.run
		button := tview.NewButton(action.label)
		button.SetSelectedFunc(func() { c.HandleKey(action.key) })
		flex.AddItem(button, 0, 1, false)
	}
	c.graphicElement = flex
	return c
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
	run := c.actions[key]
	if run == nil {
		return false
	}
	if err := run(); err != nil {
		c.showError(err, c.paneFocus())
	}
	return true
}

func (c *FxxController) SetFileActions(view, edit func()) {
	c.openViewer = view
	c.openEditor = edit
}

func (c *FxxController) Name() string {
	return c.name
}

// SetFilePanels sets active and inactive File Panels
func (c *FxxController) SetFilePanels(activeFilePanel, targetFilePanel *FilePanelController) {
	c.sourceFilePanel = activeFilePanel
	c.targetFilePanel = targetFilePanel
}

// Update refreshes the state objects for future rendering (currently does nothing).
func (c *FxxController) Update() error {
	return nil
}

// Render flushes the state objects to the screen.
func (c *FxxController) Render() error {
	log.Tracef("controller.Render() %s", c.Name())

	return nil
}

// IsVisible indicates if the status controller pane is currently initialized.
func (c *FxxController) IsVisible() bool {
	return c != nil
}

// SetVisible is not used for Functional Rune Row
func (c *FxxController) SetVisible(visible bool) error {
	return nil
}

// GetPrimitive returns graphicElement used by tview framework to render the UI interface
func (c *FxxController) GraphicElement() GraphicElement {
	return c.graphicElement
}

type fileOperation struct {
	stat                           func(string) (os.FileInfo, error)
	source, target                 *FilePanelController
	sourceRevision, targetRevision uint64
	path                           string
	info                           os.FileInfo
}

func (c *FxxController) captureFileOperation(selectEntry bool) (fileOperation, error) {
	source, target := c.sourceFilePanel, c.targetFilePanel
	if source == nil || target == nil {
		return fileOperation{}, fmt.Errorf("no active file pane")
	}
	if source.ReadOnly() || target.ReadOnly() {
		return fileOperation{}, fmt.Errorf("the selected filesystem is read-only")
	}
	path := source.GetPwd()
	if selectEntry {
		node := source.GetSelectedFileNode()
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
	if !selectEntry && !info.IsDir() {
		return fileOperation{}, fmt.Errorf("the active pane path %q is no longer a directory", path)
	}
	return fileOperation{
		source: source, target: target, sourceRevision: source.filesystemRevision,
		targetRevision: target.filesystemRevision, path: path, info: info, stat: stat,
	}, nil
}

func (op fileOperation) validate() error {
	if op.source.ReadOnly() || op.target.ReadOnly() ||
		op.source.filesystemRevision != op.sourceRevision || op.target.filesystemRevision != op.targetRevision {
		return fmt.Errorf("the filesystem context changed while confirming the operation")
	}
	current, err := op.stat(op.path)
	if err != nil {
		return fmt.Errorf("recheck operation source: %w", err)
	}
	if !os.SameFile(op.info, current) {
		return fmt.Errorf("the operation source %q has been replaced", op.path)
	}
	return nil
}

func (c *FxxController) confirmFileOperation(formID string, modal *tview.Modal, op fileOperation, apply func() error) {
	focus := op.source.GraphicElement()
	modal.AddButtons([]string{"OK", "Cancel"})
	modal.SetDoneFunc(func(_ int, label string) {
		c.closeModal()
		if label != "OK" {
			return
		}
		err := op.validate()
		if err == nil {
			err = apply()
		}
		if err != nil {
			c.showError(err, focus)
		}
	})
	c.showModalForm(formID, modal, focus)
}

// ignoreInput is used as a validator function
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

func (op fileOperation) refreshAffected() error {
	return errors.Join(op.source.Refresh(), op.target.Refresh())
}

func (c *FxxController) F2() error {
	op, err := c.captureFileOperation(true)
	if err != nil {
		return err
	}
	label := "Rename :"
	name := filepath.Base(op.path)
	modal := tview.NewModal()
	modal.SetBorder(true)
	modal.SetTitle("Rename: " + name)
	modal.SetTitleAlign(tview.AlignCenter)
	modal.GetForm().AddInputField(label, name, 20, nil, nil)
	destination := modal.GetForm().GetFormItemByLabel(label).(*tview.InputField)
	c.confirmFileOperation("formRename", modal, op, func() error {
		target, err := operationDestination(filepath.Dir(op.path), destination.GetText())
		if err != nil {
			return err
		}
		if target == op.path {
			return nil
		}
		if err := model.RenamePath(op.path, target); err != nil {
			return err
		}
		return op.refreshAffected()
	})
	return nil
}

func (c *FxxController) F5() error {
	return c.sendFileOperation("formCopy", "Copy", model.CopyPath)
}

func (c *FxxController) F6() error {
	return c.sendFileOperation("formMove", "Move", model.RenamePath)
}

func (c *FxxController) sendFileOperation(formID, action string, apply func(string, string) error) error {
	op, err := c.captureFileOperation(true)
	if err != nil {
		return err
	}
	name := filepath.Base(op.path)
	directory := op.target.GetPwd()
	label := action + " to"
	modal := tview.NewModal()
	modal.SetBorder(true)
	modal.SetTitle(action + ": " + name)
	modal.SetTitleAlign(tview.AlignCenter)
	modal.GetForm().AddInputField(label, filepath.Join(directory, name), 20, nil, nil)
	destination := modal.GetForm().GetFormItemByLabel(label).(*tview.InputField)
	c.confirmFileOperation(formID, modal, op, func() error {
		target, err := operationDestination(directory, destination.GetText())
		if err != nil {
			return err
		}
		if err := apply(op.path, target); err != nil {
			return err
		}
		return op.refreshAffected()
	})
	return nil
}

func (c *FxxController) F7() error {
	op, err := c.captureFileOperation(false)
	if err != nil {
		return err
	}
	label := "New directory name:"
	modal := tview.NewModal()
	modal.SetBorder(true)
	modal.SetTitle("Create Folder")
	modal.SetTitleAlign(tview.AlignCenter)
	modal.GetForm().AddInputField(label, "", 20, nil, nil)
	c.confirmFileOperation("formMkdir", modal, op, func() error {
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
	label := "Delete Folder"
	modal := tview.NewModal()
	modal.SetBorder(true)
	modal.SetTitle(label)
	modal.SetTitleAlign(tview.AlignCenter)
	modal.GetForm().AddInputField(label, op.path, 20, ignoreInput, nil)
	c.confirmFileOperation("formRmdir", modal, op, func() error {
		if err := os.Remove(op.path); err != nil {
			return err
		}
		return op.source.Refresh()
	})
	return nil
}

func (c *FxxController) F10() error {
	modal := tview.NewModal()
	modal.SetText("Do you want to quit the application?")
	modal.AddButtons([]string{"Quit", "Cancel"})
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
	modal := tview.NewModal()
	modal.SetTitle("File operation")
	modal.SetText(tview.Escape(err.Error()))
	modal.AddButtons([]string{"OK"})
	modal.SetDoneFunc(func(int, string) { c.closeModal() })
	c.showModalForm("fileOperationError", modal, focus)
}

func (c *FxxController) closeModal() {
	page, focus := c.modalPage, c.restoreFocus
	c.modalPage, c.restoreFocus = "", nil
	c.pages.RemovePage(page)
	c.tviewApp.SetFocus(focus)
}

func (c *FxxController) showModalForm(formID string, form *tview.Modal, focus tview.Primitive) {
	c.modalPage, c.restoreFocus = formID, focus
	c.pages.AddPage(formID, form, true, true)
	c.tviewApp.SetFocus(form)
}
