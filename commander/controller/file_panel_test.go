package controller

import (
	"testing"
	"testing/fstest"

	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
)

func TestFilePanelEnterNavigation(t *testing.T) {
	filesystem := model.NewReadOnlyFilesystemSession(fstest.MapFS{
		"work/a": {}, "work/b": {}, "work/sub/item": {}, "work/z": {},
	})
	tree, err := filesystem.ReadFileTree("/work")
	if err != nil {
		t.Fatal(err)
	}
	fileView, err := view.NewFileTreeView(tree)
	if err != nil {
		t.Fatal(err)
	}
	pane := NewFilePanelController("test")
	pane.InstallFilesystem(filesystem, fileView)
	enter := func() {
		pane.table.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), nil)
	}
	checkLocation := func(directory, selected string) {
		t.Helper()
		node := pane.GetSelectedFileNode()
		if pane.GetPwd() != directory || node == nil || node.AbsPath() != selected {
			t.Fatalf("directory = %q, selection = %v; want %q and %q", pane.GetPwd(), node, directory, selected)
		}
	}

	pane.table.Select(5, 0)
	pane.table.SetOffset(3, 0)
	enter()
	checkLocation("/work", "/work/z")
	if row, col := pane.table.GetOffset(); row != 3 || col != 0 {
		t.Fatalf("offset = (%d, %d); want (3, 0)", row, col)
	}

	pane.table.Select(4, 0)
	enter()
	// The parent row stores the current directory node.
	checkLocation("/work/sub", "/work/sub")
	enter()
	checkLocation("/work", "/work/sub")
}
