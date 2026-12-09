package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/filesearch"
)

type SearchStatus string

const (
	SearchRunning    SearchStatus = "Searching"
	SearchCancelling SearchStatus = "Cancelling"
	SearchCompleted  SearchStatus = "Completed"
	SearchPartial    SearchStatus = "Partial"
	SearchLimited    SearchStatus = "Limited"
	SearchCancelled  SearchStatus = "Cancelled"
	SearchFailed     SearchStatus = "Failed"
)

type SearchSession struct {
	ID        uint64
	ContextID filesearch.ContextID
	Pane      string
	Query     filesearch.Query
	Status    SearchStatus
	Started   time.Time
	Ended     time.Time
	Report    filesearch.Report
	Err       error
}

const (
	searchBatchSize      = 1024
	searchUpdateInterval = 100 * time.Millisecond
)

type searchWorker struct {
	session     *SearchSession
	cancel      context.CancelFunc
	done        chan struct{}
	updates     context.Context
	stopUpdates context.CancelFunc
	results     chan filesearch.Result
	progressMu  sync.Mutex
	progress    filesearch.Progress
	report      filesearch.Report
	err         error
	ended       time.Time
}

// FileSearchController belongs to the UI event loop. Dispatch must enqueue
// its callback on that loop. Workers only publish progress and result data.
type FileSearchController struct {
	dispatch func(func())
	queued   chan struct{}
	nextID   uint64
	session  *SearchSession
	work     *searchWorker
	closed   bool
}

func NewFileSearchController(dispatch func(func())) *FileSearchController {
	return &FileSearchController{dispatch: dispatch, queued: make(chan struct{}, 1)}
}

// Session is UI-owned. It becomes invalid when its filesystem is detached.
func (c *FileSearchController) Session() *SearchSession { return c.session }

func (c *FileSearchController) Start(filesystem model.FilesystemSession, pane string,
	query filesearch.Query, changed func()) error {
	if c.closed || filesystem.ContextID() == 0 {
		return fmt.Errorf("search filesystem is unavailable")
	}
	if c.work != nil {
		select {
		case <-c.work.done:
			c.work.stopUpdates()
		default:
			return fmt.Errorf("the previous search is still running or cancelling")
		}
	}
	c.nextID++
	session := &SearchSession{
		ID: c.nextID, ContextID: filesystem.ContextID(), Pane: pane, Query: query,
		Status: SearchRunning, Started: time.Now(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	updates, stopUpdates := context.WithCancel(context.Background())
	work := &searchWorker{session: session, cancel: cancel, done: make(chan struct{}),
		updates: updates, stopUpdates: stopUpdates, results: make(chan filesearch.Result, searchBatchSize)}
	c.session, c.work = session, work
	go work.run(ctx, filesystem, query)
	go c.update(work, changed)
	return nil
}

func (w *searchWorker) run(ctx context.Context, filesystem model.FilesystemSession, query filesearch.Query) {
	defer close(w.done)
	defer w.cancel()
	w.report, w.err = filesystem.WalkSearch(ctx, query, func(result filesearch.Result) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case w.results <- result:
			return nil
		}
	}, func(progress filesearch.Progress) {
		w.progressMu.Lock()
		w.progress = progress
		w.progressMu.Unlock()
	})
	w.ended = time.Now()
}

func (c *FileSearchController) update(w *searchWorker, changed func()) {
	ticker := time.NewTicker(searchUpdateInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.updates.Done():
			return
		case <-w.done:
		case <-ticker.C:
		}
		select {
		case <-w.updates.Done():
			return
		case c.queued <- struct{}{}:
		}
		ack := make(chan bool, 1)
		c.dispatch(func() {
			defer func() { <-c.queued }()
			if c.work != w || c.session != w.session || c.closed {
				ack <- true
				return
			}
			finished := c.apply(w)
			if changed != nil {
				changed()
			}
			ack <- finished
		})
		select {
		case <-w.updates.Done():
			return
		case finished := <-ack:
			if finished {
				return
			}
		}
	}
}

func (c *FileSearchController) apply(w *searchWorker) bool {
	session := w.session
	finished := false
	select {
	case <-w.done:
		finished = true
	default:
	}
	for range len(w.results) {
		session.Report.Results = append(session.Report.Results, <-w.results)
	}
	if !finished {
		w.progressMu.Lock()
		session.Report.Progress = w.progress
		w.progressMu.Unlock()
		session.Report.Matches = len(session.Report.Results)
		return false
	}

	w.report.Results = session.Report.Results
	session.Report, session.Err, session.Ended = w.report, w.err, w.ended
	switch {
	case errors.Is(w.err, context.Canceled):
		session.Status = SearchCancelled
	case w.err != nil:
		session.Status = SearchFailed
	case w.report.Limit != "":
		session.Status = SearchLimited
	case w.report.Complete:
		session.Status = SearchCompleted
	default:
		session.Status = SearchPartial
	}
	c.work = nil
	return true
}

// Cancel requests cancellation without waiting for a blocked filesystem call.
func (c *FileSearchController) Cancel() {
	if c.work != nil && c.session != nil {
		select {
		case <-c.work.done:
		default:
			c.session.Status = SearchCancelling
			c.work.cancel()
		}
	}
}

// Detach invalidates results immediately. The returned channel, when nonnil,
// closes once the worker has stopped using this filesystem.
func (c *FileSearchController) Detach(id filesearch.ContextID) <-chan struct{} {
	if c.session != nil && c.session.ContextID == id {
		c.session = nil
	}
	if c.work != nil && c.work.session.ContextID == id {
		c.work.stopUpdates()
		c.work.cancel()
		return c.work.done
	}
	return nil
}

func (c *FileSearchController) Close() {
	c.closed = true
	c.session = nil
	if c.work != nil {
		c.work.stopUpdates()
		c.work.cancel()
	}
}
