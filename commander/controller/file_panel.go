package controller

import (
	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"

	"fmt"
	log "github.com/sirupsen/logrus"
	"regexp"
)

type ViewOptionChangeListener func() error

var diffTypeColor = map[model.DiffType]tcell.Color{
	model.Added:      tcell.ColorGreen,
	model.Removed:    tcell.ColorRed,
	model.Modified:   tcell.ColorYellow,
	model.Unmodified: tcell.ColorWhite,
}

// FilePanelController holds the UI objects and data models for populating the File Tree Panel.
type FilePanelController struct {
	name               string
	table              *tview.Table
	filesystem         model.FilesystemSession
	filesystemRevision uint64
	ftv                *view.FileTreeView

	filterRegex *regexp.Regexp
	listeners   []ViewOptionChangeListener
}

func NewFilePanelController(name string) *FilePanelController {
	controller := &FilePanelController{name: name}

	table := tview.NewTable()
	table.SetBorders(false)
	table.SetSeparator('│')
	table.SetTitle(name + "Table")
	table.SetFixed(1, 0)
	table.SetSelectable(true, false)

	// SetSelectedFunc function is handler for tcell.KeyEnter
	table.SetSelectedFunc(func(row int, column int) {
		fileNode, ok := table.GetCell(row, column).Reference.(*model.FileNode)
		if !ok {
			return
		}

		FILE_NAME_COLUMN_INDEX := 3
		selectedFileName := ".."
		cellText := string(table.GetCell(row, FILE_NAME_COLUMN_INDEX).Text)
		if cellText == ".." {
			selectedFileName = fileNode.Name
			fileNode = fileNode.Parent
		}
		if err := controller.navigateTo(fileNode); err != nil {
			log.WithError(err).Error("navigate to ", fileNode.AbsPath())
			return
		}

		newSelectedRow := 1 // row that should be selected after navigateTo function is complete
		for rowIdx := 1; rowIdx < table.GetRowCount(); rowIdx++ {
			cellText = string(table.GetCell(rowIdx, FILE_NAME_COLUMN_INDEX).Text)
			if cellText == selectedFileName {
				newSelectedRow = rowIdx
				break
			}
		}

		table.SetOffset(newSelectedRow, 0)
		table.Select(newSelectedRow, 0)
	})

	table.SetSelectionChangedFunc(func(row, column int) {
		if row, _ := table.GetSelection(); row == 0 {
			// select top-most row, instead of a header
			table.Select(1, 0)
		}
	})

	table.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		var err error
		switch event.Key() {
		case tcell.KeyCtrlA:
			err = controller.toggleShowDiffType(model.Added)
		case tcell.KeyCtrlR:
			err = controller.toggleShowDiffType(model.Removed)
		case tcell.KeyCtrlO:
			err = controller.toggleShowDiffType(model.Modified)
		case tcell.KeyCtrlU:
			err = controller.toggleShowDiffType(model.Unmodified)
		}

		if err != nil {
			log.WithError(err)
		}
		return event
	})

	controller.table = table
	return controller
}

func (c *FilePanelController) SetFilterRegex(filterRegex *regexp.Regexp) {
	c.filterRegex = filterRegex
}

func (c *FilePanelController) Name() string {
	return c.name
}

func (c *FilePanelController) GetPwd() string {
	return c.ftv.ModelTree.GetPwd()
}

func (c *FilePanelController) InstallFilesystem(filesystem model.FilesystemSession, tree *view.FileTreeView) {
	c.filesystem = filesystem
	c.filesystemRevision++
	c.ftv = tree
	c.table.SetOffset(0, 0)
	c.table.Select(1, 0)
	c.renderTable()
}

func (c *FilePanelController) ReadOnly() bool {
	return c.filesystem.ReadOnly()
}

func (c *FilePanelController) Refresh() error {
	return c.loadDirectory(c.GetPwd())
}

func (c *FilePanelController) navigateTo(fileNode *model.FileNode) error {
	if fileNode.IsDir() || fileNode.AbsPath() == "/" {
		return c.loadDirectory(fileNode.AbsPath())
	}
	return nil
}

func (c *FilePanelController) loadDirectory(path string) error {
	tree, err := c.filesystem.ReadFileTree(path)
	if err != nil {
		return err
	}
	fileView, err := view.NewFileTreeView(tree)
	if err != nil {
		return err
	}
	c.ftv = fileView
	return c.Render()
}

func (c *FilePanelController) notifyOnViewOptionChangeListeners() error {
	for _, listener := range c.listeners {
		err := listener()
		if err != nil {
			log.Errorf("notifyOnViewOptionChangeListeners error: %+c", err)
			return err
		}
	}
	return nil
}

// toggleShowDiffType will show/hide the selected DiffType in the model pane.
func (c *FilePanelController) toggleShowDiffType(diffType model.DiffType) error {
	c.ftv.ToggleShowDiffType(diffType)

	err := c.Render()
	if err != nil {
		return err
	}

	// we need to render the changes to the status pane as well (not just this contoller/controller)
	return c.notifyOnViewOptionChangeListeners()
}

// Render flushes the state objects (file tree) to the pane.
func (c *FilePanelController) Render() error {
	log.Tracef("controller.Render() %s", c.Name())

	c.renderTable()
	return nil
}

func (c *FilePanelController) renderTable() {
	table := c.table

	table.Clear()
	headerColumns := []string{"Permission", "UID:GID", "Size", "Name"}
	for idx, columnName := range headerColumns {
		tableCell := tview.NewTableCell(columnName)
		tableCell.SetTextColor(tcell.ColorYellow)
		tableCell.SetAlign(tview.AlignCenter)
		table.SetCell(0, idx, tableCell)
	}

	rows, fileNodes := c.ftv.ModelTree.StringArrayBetween(0, c.ftv.ModelTree.VisibleSize())

	for idxRow, row := range rows {
		for idxCol, col := range row {
			fileNode := fileNodes[idxRow]
			cellTextColor := diffTypeColor[fileNode.Data.DiffType]

			tableCell := tview.NewTableCell(col)
			tableCell.SetTextColor(cellTextColor)
			tableCell.SetAlign(tview.AlignLeft)
			tableCell.SetReference(fileNode)

			table.SetCell(idxRow+1, idxCol, tableCell)
		}
	}

	if row, _ := table.GetSelection(); row == 0 {
		// select top-most row, instead of a header
		table.Select(1, 0)
	}
}

func (c *FilePanelController) GetSelectedFileNode() *model.FileNode {
	table := c.table
	row, column := table.GetSelection()
	if row < 1 || column < 0 {
		return nil
	}
	fileNode := table.GetCell(row, column).Reference
	node, _ := fileNode.(*model.FileNode)
	return node
}

func (c *FilePanelController) ReadSelectedFile(limit int64) (string, []byte, error) {
	path, err := c.selectedPath()
	if err != nil {
		return "", nil, err
	}
	data, err := c.filesystem.ReadViewerFile(path, limit)
	return path, data, err
}

func (c *FilePanelController) OpenSelectedEditorFile(limit int64) (string, *model.EditorFile, []byte, error) {
	path, err := c.selectedPath()
	if err != nil {
		return "", nil, nil, err
	}
	file, data, err := c.filesystem.OpenEditorFile(path, limit)
	return path, file, data, err
}

func (c *FilePanelController) selectedPath() (string, error) {
	node := c.GetSelectedFileNode()
	if node == nil {
		return "", fmt.Errorf("select a file")
	}
	return node.AbsPath(), nil
}

func (c *FilePanelController) RefreshKeepingSelection() error {
	selected := c.GetSelectedFileNode()
	row, column := c.table.GetSelection()
	tree, err := c.filesystem.ReadFileTree(c.GetPwd())
	if err != nil {
		return err
	}
	c.ftv.ModelTree = tree
	if err := c.Render(); err != nil {
		return err
	}
	if selected != nil {
		for i := 1; i < c.table.GetRowCount(); i++ {
			node, _ := c.table.GetCell(i, 0).Reference.(*model.FileNode)
			if node != nil && node.AbsPath() == selected.AbsPath() {
				c.table.Select(i, max(0, column))
				return nil
			}
		}
	}
	c.table.Select(max(1, min(row, c.table.GetRowCount()-1)), max(0, column))
	return nil
}

// IsVisible indicates if the file tree controller is currently initialized
func (c *FilePanelController) IsVisible() bool {
	return c != nil
}

// SetVisible hides or shows the File Panel (currently not used)
func (c *FilePanelController) SetVisible(visible bool) error {
	return nil
}

// GetPrimitive returns graphicElement used by tview framework to render the UI interface
func (c *FilePanelController) GraphicElement() GraphicElement {
	return c.table
}
