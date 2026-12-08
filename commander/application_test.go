package commander

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
)

func TestSwitchFilesystem(t *testing.T) {
	local := t.TempDir()
	app, err := NewApplication(tview.NewApplication(), local, local)
	if err != nil {
		t.Fatal(err)
	}

	first := fstest.MapFS{"project/nested/first": {Data: []byte("first")}}
	second := fstest.MapFS{"project/nested/second": {Data: []byte("second")}}
	const dir = "/project/nested"
	if err := app.switchFilesystem(model.NewReadOnlyFilesystemSession(first), dir, dir); err != nil {
		t.Fatal(err)
	}
	checkFile := func(table *tview.Table, want string) {
		t.Helper()
		if cell := table.GetCell(2, 0); string(cell.Text) != want {
			t.Fatalf("listed %q, want %q", cell.Text, want)
		}
	}
	left := app.AlphaPanel.GraphicElement().(*tview.Table)
	right := app.BetaPanel.GraphicElement().(*tview.Table)
	checkFile(left, "first")
	checkFile(right, "first")
	if err := app.BottomRow.F7(); err == nil {
		t.Fatal("mkdir was enabled for a read-only session")
	}

	session := model.NewReadOnlyFilesystemSession(second)
	if err := app.switchFilesystem(session, dir, "/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected missing right pane directory, got %v", err)
	}
	checkFile(left, "first")
	checkFile(right, "first")
	if err := app.AlphaPanel.Refresh(); err != nil {
		t.Fatal(err)
	}
	checkFile(left, "first")

	if err := app.switchFilesystem(session, dir, dir); err != nil {
		t.Fatal(err)
	}
	checkFile(left, "second")
	checkFile(right, "second")

	selectParent := func() {
		left.Select(1, 0)
		left.InputHandler()(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), func(tview.Primitive) {})
	}
	for _, want := range []string{"/project", "/", "/project"} {
		selectParent()
		if got := app.AlphaPanel.GetPwd(); got != want {
			t.Fatalf("navigation reached %q, want %q", got, want)
		}
	}
	if got := app.BetaPanel.GetPwd(); got != dir {
		t.Fatalf("right pane moved to %q while navigating left pane", got)
	}
}

func TestResponsiveFilePanels(t *testing.T) {
	app, leftPath, _ := operationFixture(t)
	if err := os.WriteFile(filepath.Join(leftPath, "長い[名前]"+strings.Repeat("界", 30)), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.AlphaPanel.Refresh(); err != nil {
		t.Fatal(err)
	}
	left := app.AlphaPanel.GraphicElement().(*tview.Table)
	right := app.BetaPanel.GraphicElement().(*tview.Table)
	left.Select(2, 0)
	right.Select(2, 0)
	before := app.AlphaPanel.GetSelectedFileNode()
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 120, Y: 48})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptColors(16))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	rowText := func(x, y, width int) string {
		var row strings.Builder
		for i := x; i < x+width; i++ {
			cell, _, _ := screen.Get(i, y)
			row.WriteString(cell)
		}
		return row.String()
	}
	for _, width := range []int{120, 80, 81, 120} {
		app.pages.SetRect(0, 0, width, 36)
		app.pages.Draw(screen)
		_, y, leftWidth, _ := left.GetRect()
		rightX, _, rightWidth, _ := right.GetRect()
		if leftWidth != width/2 || rightX != leftWidth || rightWidth+leftWidth != width {
			t.Fatalf("width %d: panes are %d + %d at %d", width, leftWidth, rightWidth, rightX)
		}
		if header := rowText(0, y, leftWidth); !strings.HasPrefix(header, "> A: ") {
			t.Fatalf("active pane header = %q", header)
		}
		if labels := rowText(0, y+1, leftWidth); !strings.Contains(labels, "Name") || !strings.Contains(labels, "Size") ||
			strings.Contains(labels, "UID:GID") != (width == 120) {
			t.Fatalf("width %d: columns = %q", width, labels)
		}
		_, active, _ := screen.Get(leftWidth-1, y+3)
		_, inactive, _ := screen.Get(width-1, y+3)
		if active.GetBackground() != app.theme.ActiveSelection.GetBackground() ||
			inactive.GetBackground() != app.theme.InactiveSelection.GetBackground() {
			t.Fatalf("width %d: pane selections do not fill the row: %v, %v", width, active, inactive)
		}
		if status := rowText(0, 34, width); !strings.Contains(status, "bytes") || !strings.Contains(status, "left-entry") {
			t.Fatalf("status = %q", status)
		}
		if app.AlphaPanel.GetSelectedFileNode() != before || app.activeFilePanel != app.AlphaPanel {
			t.Fatal("resizing changed the selected entry or active pane")
		}
	}
}
