package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
)

func TestNativeSearchPerformance(t *testing.T) {
	root := os.Getenv("9OFM_SEARCH_PERF_ROOT")
	if root == "" {
		t.Skip("set 9OFM_SEARCH_PERF_ROOT to an empty disposable ramfs mount")
	}
	files, err := strconv.Atoi(os.Getenv("9OFM_SEARCH_PERF_FILES"))
	if err != nil || files < 4096 || files > 110000 {
		t.Fatal("9OFM_SEARCH_PERF_FILES must be between 4096 and 110000")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected an empty mount: %v, %v", entries, err)
	}
	for i := range files {
		dir := filepath.Join(root, fmt.Sprintf("d%03d", i/512))
		if i%512 == 0 {
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d", i%512)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, size := range [][2]int{{80, 36}, {120, 48}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(size[0]), Y: vt.Row(size[1])}))
			if err != nil {
				t.Fatal(err)
			}
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()

			query := searchTestQuery()
			query.Root = root
			session := model.NewLocalFilesystemSession()
			c, queue := newSearchTestController(t)
			for _, cancelAfterFirst := range []bool{false, true} {
				page := view.NewSearchResults(view.Graphite(16))
				page.SetRect(0, 0, size[0], size[1])
				var initial, sample, retained runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&initial)
				var first, longestDraw, maxTickDelay time.Duration
				var peak uint64
				var cancelAt time.Time
				draw := func() {
					begin := time.Now()
					page.UpdateResults(c.Session().Report.Results)
					page.Draw(screen)
					longestDraw = max(longestDraw, time.Since(begin))
					if first == 0 && len(c.Session().Report.Results) > 0 {
						first = time.Since(c.Session().Started)
						if cancelAfterFirst {
							cancelAt = time.Now()
							c.Cancel()
						}
					}
					runtime.ReadMemStats(&sample)
					peak = max(peak, sample.HeapAlloc)
				}
				if err := c.Start(session, "alpha", query, draw); err != nil {
					t.Fatal(err)
				}
				tick := time.NewTicker(25 * time.Millisecond)
				deadline := time.NewTimer(3 * time.Minute)
				defer tick.Stop()
				defer deadline.Stop()
				for c.Session().Ended.IsZero() {
					select {
					case apply := <-queue:
						apply()
					case due := <-tick.C:
						maxTickDelay = max(maxTickDelay, time.Since(due))
					case <-deadline.C:
						t.Fatal("search performance run timed out")
					}
				}
				tick.Stop()
				elapsed := time.Since(c.Session().Started)
				report := c.Session().Report
				if cancelAfterFirst {
					if c.Session().Status != SearchCancelled || len(report.Results) == 0 || len(report.Results) >= files {
						t.Fatalf("cancelled search: status %s, results %d", c.Session().Status, len(report.Results))
					}
					t.Logf("cancel to terminal update %v, retained %d/%d results", time.Since(cancelAt), len(report.Results), files)
					break
				}
				if len(report.Results) != min(files, 100000) ||
					(files > 100000 && (c.Session().Status != SearchLimited || report.Limit != "results")) ||
					(files <= 100000 && c.Session().Status != SearchCompleted) {
					t.Fatalf("status %s, retained %d/%d, limit %q", c.Session().Status, len(report.Results), files, report.Limit)
				}
				runtime.GC()
				runtime.ReadMemStats(&retained)
				runtime.KeepAlive(page)
				t.Logf("%s: %d files, %d scanned, %d retained in %v (%.0f results/s), first update %v, longest update+draw %v, max 25ms tick delay %v, sampled heap increase %.2f MiB, retained heap increase %.2f MiB",
					c.Session().Status, files, report.ScannedEntries, len(report.Results), elapsed, float64(len(report.Results))/elapsed.Seconds(),
					first, longestDraw, maxTickDelay, float64(int64(peak)-int64(initial.HeapAlloc))/1048576,
					float64(int64(retained.HeapAlloc)-int64(initial.HeapAlloc))/1048576)
				c.Detach(session.ContextID())
			}
		})
	}
}
