package controller

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/filesearch"
)

const searchTestTimeout = 5 * time.Second

type searchFixture struct {
	tree      fstest.MapFS
	blockPath string
	entered   chan struct{}
	release   chan struct{}
}

func (f searchFixture) Stat(name string) (fs.FileInfo, error) { return f.Lstat(name) }
func (f searchFixture) Lstat(name string) (fs.FileInfo, error) {
	if f.entered != nil && name == f.blockPath {
		close(f.entered)
		<-f.release
		return nil, fs.ErrPermission
	}
	return fs.Lstat(f.tree, name)
}
func (f searchFixture) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(f.tree, name) }

func searchTestQuery() filesearch.Query {
	return filesearch.Query{Root: "/", Pattern: "*", IncludeFiles: true, Recursive: true}
}

func newSearchTestController(t *testing.T) (*FileSearchController, <-chan func()) {
	t.Helper()
	queue := make(chan func(), 4)
	c := NewFileSearchController(func(update func()) { queue <- update })
	t.Cleanup(c.Close)
	return c, queue
}

func awaitSearch[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(searchTestTimeout):
		t.Fatal("timed out waiting for search worker or UI update")
		var zero T
		return zero
	}
}

func finishSearch(t *testing.T, c *FileSearchController, queue <-chan func()) *SearchSession {
	t.Helper()
	timeout := time.After(searchTestTimeout)
	for c.work != nil {
		select {
		case apply := <-queue:
			apply()
		case <-timeout:
			t.Fatal("timed out waiting for terminal search status")
		}
	}
	return c.Session()
}

func TestFileSearchCancelWhileBackendBlocked(t *testing.T) {
	c, queue := newSearchTestController(t)
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	session := model.NewReadOnlyDirectorySession(searchFixture{
		tree: fstest.MapFS{"a-match": {}, "z-blocked": {}}, blockPath: "z-blocked",
		entered: entered, release: release,
	})
	if err := c.Start(session, "alpha", searchTestQuery(), nil); err != nil {
		t.Fatal(err)
	}
	awaitSearch(t, entered)
	c.Cancel()
	if s := c.Session(); s.Status != SearchCancelling || !s.Ended.IsZero() {
		t.Fatalf("blocked search status = %+v", s)
	}
	if err := c.Start(session, "beta", searchTestQuery(), nil); err == nil {
		t.Fatal("started another worker while cancellation was pending")
	}
	awaitSearch(t, queue)()
	if s := c.Session(); len(s.Report.Results) != 1 || s.Report.ScannedEntries != 2 || s.Status != SearchCancelling {
		t.Fatalf("blocked search progress = %+v", s)
	}
	close(release)
	s := finishSearch(t, c, queue)
	if s.Status != SearchCancelled || s.Ended.IsZero() || s.Report.Complete ||
		len(s.Report.Results) != 1 || s.Report.Results[0].FullPath != "/a-match" ||
		s.Report.Results[0].ContextID != session.ContextID() {
		t.Fatalf("cancelled search = %+v", s)
	}
}

func TestFileSearchBoundedQueueAndCancellation(t *testing.T) {
	c, queue := newSearchTestController(t)
	tree := fstest.MapFS{}
	for i := range searchBatchSize * 4 {
		tree[fmt.Sprintf("match-%03d", i)] = &fstest.MapFile{}
	}
	session := model.NewReadOnlyFilesystemSession(tree)
	if err := c.Start(session, "alpha", searchTestQuery(), nil); err != nil {
		t.Fatal(err)
	}
	// Withhold UI delivery until the result buffer fills.
	apply := awaitSearch(t, queue)
	timeout := time.NewTimer(searchTestTimeout)
	defer timeout.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	work := c.work
	for len(work.results) != searchBatchSize {
		select {
		case <-timeout.C:
			t.Fatal("result buffer did not fill")
		case <-ticker.C:
		}
	}
	select {
	case <-work.done:
		t.Fatal("worker completed despite result backpressure")
	default:
	}
	c.Cancel()
	awaitSearch(t, work.done)
	apply()
	s := finishSearch(t, c, queue)
	if s.Status != SearchCancelled || len(s.Report.Results) != searchBatchSize ||
		s.Report.Matches != searchBatchSize {
		t.Fatalf("cancelled buffered search: %s, %d results, %d matches", s.Status, len(s.Report.Results), s.Report.Matches)
	}
}

func TestFileSearchDetachmentAndStaleUpdates(t *testing.T) {
	c, queue := newSearchTestController(t)
	first := model.NewReadOnlyFilesystemSession(fstest.MapFS{"same": {Data: []byte("first")}})
	second := model.NewReadOnlyFilesystemSession(fstest.MapFS{"same": {Data: []byte("second")}})
	oldChanges := 0
	if err := c.Start(first, "alpha", searchTestQuery(), func() { oldChanges++ }); err != nil {
		t.Fatal(err)
	}
	oldID := c.Session().ID
	oldApply := awaitSearch(t, queue)
	awaitSearch(t, c.Detach(first.ContextID()))
	if c.Session() != nil {
		t.Fatal("detachment left old results active")
	}
	if err := c.Start(second, "beta", searchTestQuery(), nil); err != nil {
		t.Fatal(err)
	}
	oldApply()
	if oldChanges != 0 || c.Session().ContextID != second.ContextID() || c.Session().ID <= oldID ||
		len(c.Session().Report.Results) != 0 {
		t.Fatalf("stale update changed replacement session: %+v", c.Session())
	}
	s := finishSearch(t, c, queue)
	if s.Status != SearchCompleted || s.Pane != "beta" || len(s.Report.Results) != 1 ||
		s.Report.Results[0].FullPath != "/same" || s.Report.Results[0].ContextID != second.ContextID() ||
		s.Report.Results[0].Info.Size() != 6 {
		t.Fatalf("replacement search: %+v", s)
	}
}

func TestFileSearchDetachKeepsBlockedContextPinned(t *testing.T) {
	c, queue := newSearchTestController(t)
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	first := model.NewReadOnlyDirectorySession(searchFixture{
		tree: fstest.MapFS{}, blockPath: ".", entered: entered, release: release,
	})
	second := model.NewReadOnlyFilesystemSession(fstest.MapFS{"local": {}})
	if err := c.Start(first, "alpha", searchTestQuery(), nil); err != nil {
		t.Fatal(err)
	}
	awaitSearch(t, entered)
	done := c.Detach(first.ContextID())
	if done == nil || c.Session() != nil {
		t.Fatal("detach did not invalidate results and return a filesystem lease")
	}
	select {
	case <-done:
		t.Fatal("could close the detached filesystem while a read was in flight")
	default:
	}
	if err := c.Start(second, "alpha", searchTestQuery(), nil); err == nil {
		t.Fatal("a replacement worker ran alongside the detached worker")
	}
	close(release)
	awaitSearch(t, done)
	if err := c.Start(second, "alpha", searchTestQuery(), nil); err != nil {
		t.Fatal(err)
	}
	if s := finishSearch(t, c, queue); s.Status != SearchCompleted {
		t.Fatalf("search after release: %+v", s)
	}
}

func TestFileSearchFatalRootError(t *testing.T) {
	c, queue := newSearchTestController(t)
	session := model.NewReadOnlyFilesystemSession(fstest.MapFS{})
	query := searchTestQuery()
	query.Root = "/missing"
	if err := c.Start(session, "alpha", query, nil); err != nil {
		t.Fatal(err)
	}
	if s := finishSearch(t, c, queue); s.Status != SearchFailed || !errors.Is(s.Err, fs.ErrNotExist) {
		t.Fatalf("failed search: %+v", s)
	}
}
