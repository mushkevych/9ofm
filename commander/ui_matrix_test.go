package commander

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/view"
)

func TestGraphiteGeometryMatrix(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("one\ntwo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, colors := range []int{0, 16, 1 << 24} {
		for _, size := range []vt.Coord{
			{X: 80, Y: 36}, {X: 81, Y: 37}, {X: 100, Y: 40}, {X: 120, Y: 48}, {X: 160, Y: 60},
			{X: 160, Y: 24}, {X: 60, Y: 20}, {X: 1, Y: 1}, {},
		} {
			t.Run(fmt.Sprintf("%d_colors/%dx%d", colors, size.X, size.Y), func(t *testing.T) {
				// Use a real screen buffer for transient zero-sized layout rectangles.
				terminal := vt.NewMockTerm(vt.MockOptSize{X: max(1, size.X), Y: max(1, size.Y)})
				ui, screen := startMockUI(t, terminal, colors)
				t.Cleanup(screen.Fini)
				app, err := NewApplication(ui, dir, dir)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(app.Close)
				if got := screen.Colors(); got != colors {
					t.Fatalf("capability = %d, want %d", got, colors)
				}
				app.AlphaPanel.GraphicElement().(*tview.Table).Select(2, 0)
				w, h := int(size.X), int(size.Y)
				for _, mode := range []struct {
					key           tcell.Key
					page, heading string
				}{
					{tcell.KeyNUL, mainPage, "9ofm"},
					{tcell.KeyF3, fileViewerPage, "VIEW [RO]"},
					{tcell.KeyF4, fileEditorPage, "EDIT"},
				} {
					if mode.page != mainPage {
						fileOperationKey(app, mode.key)
					}
					if name, _ := app.pages.GetFrontPage(); name != mode.page {
						t.Fatalf("front page = %s, want %s", name, mode.page)
					}
					app.pages.SetRect(0, 0, w, h)
					app.pages.Draw(screen)
					if w > 1 {
						footer := terminalRow(screen, h-1, w)
						if !strings.Contains(footer, "Exit") {
							t.Fatalf("missing exit in %q", footer)
						}
						for x := 0; x < w; x++ {
							_, style, _ := screen.Get(x, h-1)
							if style.GetBackground() != app.theme.Footer.GetBackground() {
								t.Fatalf("footer cell %d has style %v", x, style)
							}
						}
						if !strings.Contains(terminalRow(screen, 0, w), mode.heading) {
							t.Fatalf("missing %s header", mode.heading)
						}
						if mode.page == mainPage && view.BelowMinimum(w, h) &&
							!strings.Contains(terminalRow(screen, h-2, w), "Terminal too small") {
							t.Fatal("missing size warning")
						}
						if mode.page == mainPage && colors == 0 && !view.BelowMinimum(w, h) {
							_, style, _ := screen.Get(w/2-1, 4)
							if !style.HasReverse() {
								t.Fatal("monochrome active selection lost reverse video")
							}
						}
					}
					if mode.page != mainPage {
						fileOperationKey(app, tcell.KeyEscape)
					}
				}
			})
		}
	}
}

func TestGraphiteTerminalResizeEvents(t *testing.T) {
	dir := t.TempDir()
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 120, Y: 48})
	ui, screen := startMockUI(t, terminal, 16)
	app, err := NewApplication(ui, dir, dir)
	if err != nil {
		screen.Fini()
		t.Fatal(err)
	}
	defer app.Close()

	type frame struct {
		size           vt.Coord
		footer, status string
	}
	frames := make(chan frame, 16)
	ui.SetAfterDrawFunc(func(screen tcell.Screen) {
		w, h := screen.Size()
		f := frame{vt.Coord{X: vt.Col(w), Y: vt.Row(h)}, terminalRow(screen, h-1, w), terminalRow(screen, h-2, w)}
		select {
		case frames <- f:
		default:
		}
	})
	done := make(chan error, 1)
	go func() { done <- ui.Run() }()
	defer func() {
		ui.Stop()
		if err := <-done; err != nil {
			t.Errorf("application loop: %v", err)
		}
	}()

	for i, size := range []vt.Coord{{X: 120, Y: 48}, {X: 80, Y: 36}, {X: 160, Y: 24}, {X: 60, Y: 20}, {X: 120, Y: 48}} {
		if i > 0 {
			terminal.SetSize(size)
		}
		timeout := time.NewTimer(5 * time.Second)
		for matched := false; !matched; {
			select {
			case f := <-frames:
				matched = f.size == size && strings.Contains(f.footer, "Exit") &&
					strings.Contains(f.status, "Terminal too small") == view.BelowMinimum(int(size.X), int(size.Y))
			case <-timeout.C:
				t.Fatalf("no complete frame after resize to %v", size)
			}
		}
		timeout.Stop()
	}
}

func startMockUI(t *testing.T, terminal vt.MockTerm, colors int) (*tview.Application, tcell.Screen) {
	t.Helper()
	screen, err := tcell.NewTerminfoScreenFromTty(terminal, tcell.OptColors(colors))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	ui := tview.NewApplication()
	ui.SetScreen(screen)
	return ui, screen
}

func terminalRow(screen tcell.Screen, y, width int) string {
	var row strings.Builder
	for x := 0; x < width; x++ {
		cell, _, _ := screen.Get(x, y)
		row.WriteString(cell)
	}
	return row.String()
}
