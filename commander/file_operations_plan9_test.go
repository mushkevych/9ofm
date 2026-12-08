package commander

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
)

func TestMoveReportsPartialCompletionAndRefreshesPanes(t *testing.T) {
	app, left, right := operationFixture(t)
	source := filepath.Join(left, "left-entry")
	target := filepath.Join(right, "left-entry")
	screen := operationScreen(t, app)
	sourcePane := app.AlphaPanel.GraphicElement().(*tview.Table)
	targetPane := app.BetaPanel.GraphicElement().(*tview.Table)
	app.tviewApp.SetFocus(sourcePane)
	sourcePane.Select(2, 0)
	fileOperationKey(app, tcell.KeyF6)
	// An external change lets the test distinguish refreshing the source
	// pane from showing only the new destination entry.
	if err := os.WriteFile(filepath.Join(left, "marker"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(left, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(left, 0700); err != nil {
			t.Error(err)
		}
	})
	pressOperationButton(app, operationModal(t, app).GetButton(0))
	if page, _ := app.pages.GetFrontPage(); page != "fileOperationError" {
		t.Fatalf("partial move opened %q", page)
	}
	app.pages.Draw(screen)
	if got := operationDialogText(app, screen); !strings.Contains(got, "move incomplete") || !strings.Contains(got, "was published") {
		t.Fatalf("partial move dialog = %q", got)
	}
	assertOperationFile(t, source, "fixture")
	assertOperationFile(t, target, "fixture")
	if got := string(sourcePane.GetCell(3, 0).Text); got != "marker" {
		t.Fatalf("source pane did not refresh: %q", got)
	}
	if got := string(targetPane.GetCell(2, 0).Text); got != "left-entry" {
		t.Fatalf("destination pane did not refresh: %q", got)
	}
	fileOperationKey(app, tcell.KeyEscape)
	if app.tviewApp.GetFocus() != sourcePane {
		t.Fatal("dismissing the partial-move dialog did not restore source focus")
	}
}
