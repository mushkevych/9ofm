package controller

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/clipperhouse/displaywidth"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"
	log "github.com/sirupsen/logrus"
)

type ViewOptionChangeListener func() error

// FilePanelController displays a directory within the active filesystem session.
type FilePanelController struct {
	theme              view.Theme
	active             bool
	tableWidth         int
	name               string
	table              *tview.Table
	filesystem         model.FilesystemSession
	filesystemRevision uint64
	ftv                *view.FileTreeView

	filterRegex *regexp.Regexp
	listeners   []ViewOptionChangeListener
}

func NewFilePanelController(name string, themes ...view.Theme) *FilePanelController {
	theme := view.Graphite(16)
	if len(themes) > 0 {
		theme = themes[0]
	}
	controller := &FilePanelController{name: name, theme: theme}

	table := tview.NewTable()
	table.SetBorders(false)
	table.SetSeparator('│')
	table.SetScrollBarVisibility(tview.ScrollBarNever)
	table.SetBordersColor(theme.InactiveBorder.GetForeground())
	table.SetDrawFunc(controller.drawPaneHeader)
	table.SetFixed(1, 0)
	table.SetSelectable(true, false)

	table.SetSelectedFunc(func(row int, column int) {
		fileNode, ok := table.GetCell(row, column).Reference.(*model.FileNode)
		if !ok {
			return
		}

		selectedFileName := ".."
		if fileNode.AbsPath() == controller.GetPwd() && fileNode.Parent != nil {
			selectedFileName = fileNode.Name
			fileNode = fileNode.Parent
		}
		if err := controller.navigateTo(fileNode); err != nil {
			log.WithError(err).Error("navigate to ", fileNode.AbsPath())
			return
		}

		newSelectedRow := 1
		for rowIdx := 1; rowIdx < table.GetRowCount(); rowIdx++ {
			node, _ := table.GetCell(rowIdx, 0).Reference.(*model.FileNode)
			if node != nil && node.Name == selectedFileName {
				newSelectedRow = rowIdx
				break
			}
		}

		table.SetOffset(newSelectedRow, 0)
		table.Select(newSelectedRow, 0)
	})

	table.SetSelectionChangedFunc(func(row, column int) {
		if row, _ := table.GetSelection(); row == 0 {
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
	controller.SetActive(false)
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

func (c *FilePanelController) toggleShowDiffType(diffType model.DiffType) error {
	c.ftv.ToggleShowDiffType(diffType)

	err := c.Render()
	if err != nil {
		return err
	}

	return c.notifyOnViewOptionChangeListeners()
}

// Render rebuilds the pane from its file tree.
func (c *FilePanelController) Render() error {
	log.Tracef("controller.Render() %s", c.Name())

	c.renderTable()
	return nil
}

func (c *FilePanelController) renderTable() {
	table := c.table

	table.Clear()
	columns := paneColumns(c.tableWidth)
	for index, column := range columns {
		label := displaywidth.TruncateString(column.title, column.width, "")
		cell := tview.NewTableCell(label + strings.Repeat(" ", column.width-displaywidth.String(label)))
		cell.SetStyle(c.theme.ColumnHeader)
		cell.SetSelectable(false)
		cell.SetMaxWidth(column.width)
		cell.SetAlign(column.align)
		table.SetCell(0, index, cell)
	}

	rows, nodes := c.ftv.ModelTree.StringArrayBetween(0, c.ftv.ModelTree.VisibleSize())
	for index, raw := range rows {
		node := nodes[index]
		name, size := raw[3], raw[2]
		if node.IsDir() {
			size = "DIR"
			name += "/"
		}
		values := [4]string{name, size, node.Data.FileInfo.Mode.String(), raw[1]}
		for i, column := range columns {
			cell := tview.NewTableCell(tview.Escape(view.SingleLine(values[i])))
			style := c.theme.Metadata
			if i == 0 {
				style = c.theme.Content
				switch node.Data.DiffType {
				case model.Added:
					style = c.theme.Success
				case model.Removed:
					style = c.theme.Error
				case model.Modified:
					style = c.theme.Warning
				}
			}
			cell.SetStyle(style)
			cell.SetAlign(column.align)
			cell.SetMaxWidth(column.width)
			cell.SetReference(node)
			table.SetCell(index+1, i, cell)
		}
	}

	if row, _ := table.GetSelection(); row == 0 {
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

// LocateSearchResult opens the containing directory and highlights the result.
func (c *FilePanelController) LocateSearchResult(result filesearch.Result) error {
	if err := c.filesystem.ValidateSearchResult(result); err != nil {
		return err
	}
	tree, err := c.filesystem.ReadFileTree(path.Dir(result.FullPath))
	if err != nil {
		return err
	}
	fileView, err := view.NewFileTreeView(tree)
	if err != nil {
		return err
	}
	_, nodes := tree.StringArrayBetween(0, tree.VisibleSize())
	for index, node := range nodes {
		if node.AbsPath() == result.FullPath {
			if err := c.filesystem.ValidateSearchResult(result); err != nil {
				return err
			}
			c.ftv = fileView
			c.renderTable()
			c.table.SetOffset(index+1, 0)
			c.table.Select(index+1, 0)
			return nil
		}
	}
	return fmt.Errorf("search result is missing from its containing directory")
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

func (c *FilePanelController) IsVisible() bool {
	return c != nil
}

// SetVisible satisfies Renderer. Pane visibility is managed by the layout.
func (c *FilePanelController) SetVisible(visible bool) error {
	return nil
}

func (c *FilePanelController) GraphicElement() GraphicElement {
	return c.table
}

func (c *FilePanelController) SetActive(active bool) {
	c.active = active
	style := c.theme.InactiveSelection
	if active {
		style = c.theme.ActiveSelection
	}
	c.table.SetSelectedStyle(style.GetForeground(), style.GetBackground(), style.GetAttributes())
}

type paneColumn struct {
	title        string
	width, align int
}

func paneColumns(width int) []paneColumn {
	columns := []paneColumn{
		{"Name", 16, tview.AlignLeft},
		{"Size", 9, tview.AlignRight},
		{"Permission", 12, tview.AlignLeft},
		{"UID:GID", 18, tview.AlignLeft},
	}
	if width <= 0 {
		return columns
	}
	used := 0
	for i, column := range columns {
		used += column.width
		if i > 0 {
			used++
		}
	}
	for used > width && len(columns) > 2 {
		used -= columns[len(columns)-1].width + 1
		columns = columns[:len(columns)-1]
	}
	if width <= columns[1].width+1 {
		return []paneColumn{{"Name", width, tview.AlignLeft}}
	}
	columns[0].width += width - used
	return columns
}

func (c *FilePanelController) drawPaneHeader(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
	if c.tableWidth != width {
		c.tableWidth = width
		if c.ftv != nil {
			c.renderTable()
		}
	}
	style, marker := c.theme.InactiveBorder, "  "
	if c.active {
		style, marker = c.theme.ColumnHeader, "> "
	}
	pane := "A"
	if c.name == "betaFilePanel" {
		pane = "B"
	}
	label := marker + pane + ": "
	if c.ftv != nil {
		label += view.FitSuffix(view.SingleLine(c.GetPwd()), width-displaywidth.String(label))
	}
	view.DrawLine(screen, x, y, width, label, style)
	return x, y + 1, width, max(0, height-1)
}

func (c *FilePanelController) SelectionDetails(width int) string {
	node := c.GetSelectedFileNode()
	if node == nil {
		return ""
	}
	name := node.Name
	if node.AbsPath() == c.GetPwd() {
		name = ".."
	}
	info := node.Data.FileInfo
	size := fmt.Sprintf("%d bytes", info.Size)
	if info.IsDir() {
		size = "DIR"
	}
	details := fmt.Sprintf("%s | %s:%s | %s", size, info.Uid, info.Gid, info.Mode)
	if info.Err != nil {
		details = "Metadata unavailable: " + info.Err.Error()
	}
	nameWidth := min(width/2, width-displaywidth.String(view.SingleLine(details))-3)
	if nameWidth <= 0 {
		return details
	}
	return view.FitSuffix(view.SingleLine(name), nameWidth) + " | " + details
}
