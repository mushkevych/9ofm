package commander

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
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
		if cell := table.GetCell(2, 3); string(cell.Text) != want {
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
