package controller

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/system"
	log "github.com/sirupsen/logrus"
)

// FxxController defines the bottom UI row with F1-F12 functional keys, and related properties and functions
type FxxController struct {
	tviewApp       *tview.Application
	pages          *tview.Pages
	name           string
	graphicElement GraphicElement

	sourceFilePanel *FilePanelController
	targetFilePanel *FilePanelController
	openViewer      func()
	openEditor      func()
}

// NewFxxController creates a new controller object attached the the global [tview] screen object.
func NewFxxController(tviewApp *tview.Application, pages *tview.Pages) (controller *FxxController) {
	controller = new(FxxController)

	// populate main fields
	controller.tviewApp = tviewApp
	controller.pages = pages
	controller.name = "bottom_row"

	// create tview graphicElement
	buttonHeight := 3 // number of rows
	buttonWidth := 10 // number of chars

	buttonFactory := func(label string, handler func()) *tview.Button {
		button := tview.NewButton(label)
		button.SetSelectedFunc(handler)
		button.SetBorder(false)
		button.SetRect(0, 0, buttonWidth, buttonHeight)
		return button
	}

	buttonF2 := buttonFactory("F2: RENAME", nil)
	buttonF3 := buttonFactory("F3: VIEW", func() {
		if controller.openViewer != nil {
			controller.openViewer()
		}
	})
	buttonF4 := buttonFactory("F4: EDIT", func() {
		if controller.openEditor != nil {
			controller.openEditor()
		}
	})
	buttonF5 := buttonFactory("F5: COPY", func() {
		if err := controller.F5(); err != nil {
			system.MessageBus.Error(err.Error())
		}
	})
	buttonF6 := buttonFactory("F6: MOVE", func() { _ = controller.F6 })
	buttonF7 := buttonFactory("F7: MKDIR", func() { _ = controller.F7 })
	buttonF8 := buttonFactory("F8: RM", func() { _ = controller.F8 })
	buttonF9 := buttonFactory("F9: TERM", nil)
	buttonF10 := buttonFactory("F10: EXIT", func() { _ = controller.F10 })

	flex := tview.NewFlex()
	flex.SetDirection(tview.FlexColumn)
	flex.AddItem(buttonF2, 0, 1, false)
	flex.AddItem(buttonF3, 0, 1, false)
	flex.AddItem(buttonF4, 0, 1, false)
	flex.AddItem(buttonF5, 0, 1, false)
	flex.AddItem(buttonF6, 0, 1, false)
	flex.AddItem(buttonF7, 0, 1, false)
	flex.AddItem(buttonF8, 0, 1, false)
	flex.AddItem(buttonF9, 0, 1, false)
	flex.AddItem(buttonF10, 0, 1, false)
	controller.graphicElement = flex

	controller.graphicElement.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		var err error
		switch event.Key() {
		case tcell.KeyF2:
			err = controller.F2()
		case tcell.KeyF5:
			err = controller.F5()
		case tcell.KeyF6:
			err = controller.F6()
		case tcell.KeyF7:
			err = controller.F7()
		case tcell.KeyF8:
			err = controller.F8()
		case tcell.KeyF10:
			err = controller.F10()
		}

		if err != nil {
			system.MessageBus.Error(err.Error())
		}
		return event
	})

	return controller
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

// *** F1-F12 Functions ***
// quit is the tview callback invoked when the user hits Ctrl+C
func (c *FxxController) exit() error {
	c.tviewApp.Stop()
	return nil
}

func (c *FxxController) dummy() error {
	return nil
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
	modal.AddButtons([]string{"OK", "Cancel"})
	modal.SetDoneFunc(func(_ int, label string) {
		switch label {
		case "OK":
			err := op.validate()
			if err == nil {
				err = apply()
			}
			if err != nil {
				system.MessageBus.Error(err.Error())
			}
			c.hideModalForm(formID, op.source)
		case "Cancel":
			c.hideModalForm(formID, op.source)
		}
	})
	c.showModalForm(formID, modal)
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
	modalWindow := tview.NewModal()
	modalWindow.SetText("Do you want to quit the application?")
	modalWindow.AddButtons([]string{"Quit", "Cancel"})
	modalWindow.SetDoneFunc(func(buttonIndex int, buttonLabel string) {
		if buttonLabel == "Quit" {
			_ = c.exit()
		}
	})

	// Display and focus the dialog
	c.tviewApp.SetRoot(modalWindow, false)

	return nil
}

func (c *FxxController) hideModalForm(formId string, source *FilePanelController) {
	c.pages.HidePage(formId)
	c.pages.RemovePage(formId)
	c.tviewApp.SetFocus(source.GraphicElement())
}

func (c *FxxController) showModalForm(formId string, form tview.Primitive) {
	c.pages.AddPage(
		formId,
		form,
		false,
		true,
	)
}
