package view

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"

	tview "codeberg.org/tslocum/cview"
	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/filesearch"
)

type SearchSort int

const (
	SearchDiscovery SearchSort = iota
	SearchBasename
	SearchPath
	SearchSize
	SearchModified
	SearchType
)

const searchRowsStart = 4
const searchRowsEnd = 3

// SearchResults draws only the visible rows. Ordering uses indexes into the
// session results, so sorting and incoming batches preserve the current entry.
type SearchResults struct {
	*tview.Box
	theme Theme
	bar   *ActionBar

	heading, status string
	results         []filesearch.Result
	order           []int
	scratch         []int
	sort            SearchSort
	cursor, top     int
	horizontal      int
	marked          map[string]bool
}

func NewSearchResults(theme Theme, actions ...Action) *SearchResults {
	return &SearchResults{Box: tview.NewBox(), theme: theme, bar: NewActionBar(theme, actions...)}
}

func (p *SearchResults) SetSummary(heading, status string) {
	p.heading, p.status = heading, status
}

func (p *SearchResults) UpdateResults(results []filesearch.Result) {
	old := len(p.order)
	p.results = results
	if len(results) == old {
		return
	}
	selected := p.selectedIndex()
	for i := old; i < len(results); i++ {
		p.order = append(p.order, i)
	}
	if p.sort == SearchDiscovery {
		return
	}
	added := p.order[old:]
	slices.SortFunc(added, p.compare)
	existing := p.order[:old]
	merged := slices.Grow(p.scratch[:0], len(p.order))
	for len(existing) != 0 && len(added) != 0 {
		if p.compare(existing[0], added[0]) <= 0 {
			merged = append(merged, existing[0])
			existing = existing[1:]
		} else {
			merged = append(merged, added[0])
			added = added[1:]
		}
	}
	p.order, p.scratch = append(append(merged, existing...), added...), p.order[:0]
	p.restoreCursor(selected)
}

func (p *SearchResults) SortOrder() SearchSort { return p.sort }

func (p *SearchResults) SetSort(order SearchSort) {
	selected := p.selectedIndex()
	p.sort = order
	slices.SortFunc(p.order, p.compare)
	p.restoreCursor(selected)
}

func (p *SearchResults) compare(a, b int) int {
	left, right := p.results[a], p.results[b]
	var order int
	switch p.sort {
	case SearchDiscovery:
		return cmp.Compare(a, b)
	case SearchBasename:
		order = cmp.Compare(path.Base(left.FullPath), path.Base(right.FullPath))
	case SearchSize:
		order = cmp.Compare(left.Info.Size(), right.Info.Size())
	case SearchModified:
		order = left.Info.ModTime().Compare(right.Info.ModTime())
	case SearchType:
		order = cmp.Compare(entryType(left.Info), entryType(right.Info))
	}
	if order == 0 {
		order = cmp.Compare(left.FullPath, right.FullPath)
	}
	return order
}

func (p *SearchResults) selectedIndex() int {
	if p.cursor < len(p.order) {
		return p.order[p.cursor]
	}
	return -1
}

func (p *SearchResults) Selected() (filesearch.Result, bool) {
	if i := p.selectedIndex(); i >= 0 {
		return p.results[i], true
	}
	return filesearch.Result{}, false
}

// OperationSelection returns marked results in display order, or the current row.
func (p *SearchResults) OperationSelection() []filesearch.Result {
	if len(p.marked) == 0 {
		if result, ok := p.Selected(); ok {
			return []filesearch.Result{result}
		}
		return nil
	}
	results := make([]filesearch.Result, 0, len(p.marked))
	for _, index := range p.order {
		result := p.results[index]
		if p.marked[result.FullPath] {
			results = append(results, result)
		}
	}
	return results
}

// ReplaceResults rebuilds the row index after a file operation.
func (p *SearchResults) ReplaceResults(results []filesearch.Result, renamed map[string]string) {
	selected, _ := p.Selected()
	if replacement, ok := renamed[selected.FullPath]; ok {
		selected.FullPath = replacement
	}
	marked := make(map[string]bool, len(p.marked))
	for from, to := range renamed {
		if p.marked[from] {
			marked[to] = true
		}
	}
	p.results = results
	p.order = p.order[:0]
	selectedIndex := -1
	for i, result := range results {
		p.order = append(p.order, i)
		if result.FullPath == selected.FullPath {
			selectedIndex = i
		}
		if p.marked[result.FullPath] {
			marked[result.FullPath] = true
		}
	}
	p.marked = marked
	slices.SortFunc(p.order, p.compare)
	p.restoreCursor(selectedIndex)
}

func (p *SearchResults) restoreCursor(selected int) {
	if selected >= 0 {
		if row, found := slices.BinarySearchFunc(p.order, selected, p.compare); found {
			p.top = max(0, p.top+row-p.cursor)
			p.cursor = row
		}
	}
	p.revealCursor()
}

func (p *SearchResults) rowCount() int {
	_, _, _, h := p.GetRect()
	return max(1, h-searchRowsStart-searchRowsEnd)
}

func (p *SearchResults) revealCursor() {
	p.cursor = max(0, min(p.cursor, len(p.order)-1))
	p.top = min(p.top, p.cursor)
	p.top = max(p.top, p.cursor-p.rowCount()+1)
	p.top = min(p.top, max(0, len(p.order)-p.rowCount()))
	p.horizontal = min(p.horizontal, p.lastHorizontalOffset())
}

func (p *SearchResults) SetRect(x, y, width, height int) {
	p.Box.SetRect(x, y, width, height)
	p.bar.SetRect(x, y+max(0, height-1), width, min(1, height))
	p.revealCursor()
}

func (p *SearchResults) Draw(screen tcell.Screen) {
	if !p.GetVisible() {
		return
	}
	x, y, width, height := p.GetRect()
	if height == 0 {
		return
	}
	p.bar.Draw(screen)
	if height < searchRowsStart+searchRowsEnd+1 {
		if height > 1 {
			DrawLine(screen, x, y, width, "Resize to show search results", p.theme.Warning)
		}
		return
	}
	screen.HideCursor()
	DrawLine(screen, x, y, width, " Search Results", p.theme.Header)
	DrawLine(screen, x, y+1, width, p.heading, p.theme.StatusLine)
	DrawLine(screen, x, y+2, width, p.status, p.theme.StatusLine)
	pathWidth, size, mode := searchColumns(width)
	p.drawRow(screen, x, y+3, pathWidth, size, mode, "Type", "Full Path", "Size", "Mode", p.theme.ColumnHeader)
	for row := 0; row < p.rowCount(); row++ {
		line := y + searchRowsStart + row
		index := p.top + row
		if index >= len(p.order) {
			DrawLine(screen, x, line, width, "", p.theme.Content)
			continue
		}
		result := p.results[p.order[index]]
		style := p.theme.Content
		if index == p.cursor {
			style = p.theme.ActiveSelection
		}
		kind := entryType(result.Info)
		if p.marked[result.FullPath] {
			kind += " *"
		}
		p.drawRow(screen, x, line, pathWidth, size, mode, kind,
			scrollSearchPath(result.FullPath, p.horizontal), fmt.Sprint(result.Info.Size()),
			fmt.Sprintf("%03o", result.Info.Mode().Perm()), style)
	}
	selected := ""
	if result, ok := p.Selected(); ok {
		selected = "Selected: " + scrollSearchPath(result.FullPath, p.horizontal)
	}
	DrawLine(screen, x, y+height-3, width, selected, p.theme.StatusLine)
	DrawLine(screen, x, y+height-2, width, fmt.Sprintf("←/→ Scroll path  ·  Ins Mark  ·  Ctrl+A Mark all  ·  %d marked", len(p.marked)), p.theme.StatusLine)
}

func searchColumns(width int) (pathWidth, size, mode int) {
	if width >= 100 {
		size, mode = 12, 6
	}
	return max(0, width-5-size-mode), size, mode
}

func (p *SearchResults) drawRow(screen tcell.Screen, x, y, pathWidth, size, mode int,
	kind, pathText, sizeText, modeText string, style tcell.Style) {
	_, _, totalWidth, _ := p.GetRect()
	DrawLine(screen, x, y, min(5, totalWidth), kind, style)
	DrawLine(screen, x+5, y, pathWidth, pathText, style)
	DrawLine(screen, x+5+pathWidth, y, size, sizeText, style)
	DrawLine(screen, x+5+pathWidth+size, y, mode, modeText, style)
}

func entryType(info fs.FileInfo) string {
	switch {
	case info.IsDir():
		return "D"
	case info.Mode().IsRegular():
		return "F"
	case info.Mode()&fs.ModeSymlink != 0:
		return "L"
	default:
		return "?"
	}
}

func scrollSearchPath(text string, offset int) string {
	text = SingleLine(text)
	if offset == 0 {
		return text
	}
	graphemes := displaywidth.StringGraphemes(text)
	start := 0
	for offset > 0 && graphemes.Next() {
		start += len(graphemes.Value())
		offset -= graphemes.Width()
	}
	if start == len(text) {
		return ""
	}
	return "…" + text[start:]
}

func (p *SearchResults) lastHorizontalOffset() int {
	result, ok := p.Selected()
	if !ok {
		return 0
	}
	_, _, width, _ := p.GetRect()
	pathWidth, _, _ := searchColumns(width)
	pathLength := displaywidth.String(SingleLine(result.FullPath))
	if pathLength <= pathWidth {
		return 0
	}
	return pathLength - pathWidth + 1
}

func (p *SearchResults) move(delta int) {
	p.cursor += delta
	p.revealCursor()
}

func (p *SearchResults) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return p.WrapInputHandler(func(event *tcell.EventKey, _ func(tview.Primitive)) {
		if !event.Pressed() || p.bar.HandleKey(event.Key()) {
			return
		}
		switch event.Key() {
		case tcell.KeyInsert:
			if result, ok := p.Selected(); ok {
				if p.marked[result.FullPath] {
					delete(p.marked, result.FullPath)
				} else {
					if p.marked == nil {
						p.marked = make(map[string]bool)
					}
					p.marked[result.FullPath] = true
				}
			}
		case tcell.KeyCtrlA:
			p.marked = make(map[string]bool, len(p.results))
			for _, result := range p.results {
				p.marked[result.FullPath] = true
			}
		case tcell.KeyUp:
			p.move(-1)
		case tcell.KeyDown:
			p.move(1)
		case tcell.KeyPgUp:
			p.move(-p.rowCount())
		case tcell.KeyPgDn:
			p.move(p.rowCount())
		case tcell.KeyHome:
			p.move(-len(p.order))
		case tcell.KeyEnd:
			p.move(len(p.order))
		case tcell.KeyLeft:
			p.horizontal = max(0, p.horizontal-8)
		case tcell.KeyRight:
			p.horizontal = min(p.horizontal+8, p.lastHorizontalOffset())
		}
	})
}

func (p *SearchResults) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return p.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, focus func(tview.Primitive)) (bool, tview.Primitive) {
		if consumed, capture := p.bar.MouseHandler()(action, event, focus); consumed {
			return true, capture
		}
		x, y := event.Position()
		px, py, width, height := p.GetRect()
		if x < px || x >= px+width || y < py+searchRowsStart || y >= py+height-searchRowsEnd {
			return false, nil
		}
		switch action {
		case tview.MouseScrollUp:
			p.move(-3)
		case tview.MouseScrollDown:
			p.move(3)
		case tview.MouseLeftClick:
			p.cursor = p.top + y - py - searchRowsStart
			p.revealCursor()
			focus(p)
		default:
			return false, nil
		}
		return true, nil
	})
}
