package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/fileops"
)

type operationWork struct {
	cancel context.CancelFunc
	done   chan struct{}

	// The worker writes one snapshot. The UI consumes it through the event
	// queue, without scheduling a callback for every read or write.
	mu       sync.Mutex
	progress fileops.Progress
	result   fileops.Result
	err      error

	canceling bool // UI thread only
}

func (c *FxxController) EnableOperationWorkers() { c.operationWorkers = true }
func (c *FxxController) OperationActive() bool   { return c.operationWork.Load() != nil }

func (c *FxxController) BlocksContextChanges() bool {
	return c.operationShutdown.Load() || c.OperationActive()
}

// StopOperations runs after the event loop exits. The worker can finish
// cleanup without a screen or an event queue consumer.
func (c *FxxController) StopOperations() {
	c.operationUpdateMu.Lock()
	c.operationShutdown.Store(true)
	work := c.operationWork.Swap(nil)
	c.operationUpdateMu.Unlock()
	if work != nil {
		work.cancel()
		<-work.done
	}
}

func (c *FxxController) runOperation(action, target string, op fileOperation, apply func(context.Context) (fileops.Result, error)) error {
	if !c.operationWorkers {
		result, err := apply(context.Background())
		return op.refreshResult(target, result, err)
	}
	c.operationUpdateMu.Lock()
	defer c.operationUpdateMu.Unlock()
	if c.BlocksContextChanges() {
		return fmt.Errorf("the application is busy or shutting down")
	}

	ctx, cancel := context.WithCancel(context.Background())
	work := &operationWork{cancel: cancel, done: make(chan struct{}), progress: fileops.Progress{Phase: fileops.PhaseValidate}}
	c.operationWork.Store(work)
	ctx = fileops.WithProgress(ctx, func(progress fileops.Progress) {
		work.mu.Lock()
		work.progress = progress
		work.mu.Unlock()
	})

	focus := op.restoreFocus()
	modal := view.NewDialog(c.theme, c.theme.Content)
	modal.SetTitle("File operation in progress")
	modal.AddButtons([]string{"Cancel"})
	update := func() {
		work.mu.Lock()
		p := work.progress
		work.mu.Unlock()
		body := fmt.Sprintf("%s\nFrom %q", action, op.path)
		if target != "" {
			body += fmt.Sprintf("\nTo %q", target)
		}
		body += "\n" + progressPhase(p.Phase)
		if p.Total > 0 {
			body += fmt.Sprintf(" · %d / %d bytes", p.Bytes, p.Total)
		} else if p.Bytes > 0 {
			body += fmt.Sprintf(" · %d bytes", p.Bytes)
		}
		if p.TotalFiles > 0 {
			body += fmt.Sprintf(" · %d / %d entries", p.Files, p.TotalFiles)
		}
		if work.canceling {
			body += "\nCancellation requested. Waiting for the current step to finish."
		}
		modal.SetText(tview.Escape(body))
	}
	modal.SetDoneFunc(func(int, string) {
		c.cancelOperation()
		update()
	})
	update()
	c.showModalForm("fileOperationProgress", modal, focus)
	go func() {
		defer close(work.done)
		defer cancel()
		work.result, work.err = apply(ctx)
	}()
	go c.operationUpdates(work, update, func() {
		c.operationWork.Store(nil)
		c.closeModal()
		err := op.refreshResult(target, work.result, work.err)
		if err != nil {
			c.showError(err, focus)
		}
	})
	return nil
}

func (c *FxxController) operationUpdates(work *operationWork, update, finish func()) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-work.done:
			c.tviewApp.QueueUpdateDraw(func() {
				c.operationUpdateMu.Lock()
				defer c.operationUpdateMu.Unlock()
				if c.operationWork.Load() == work {
					finish()
				}
			})
			return
		case <-ticker.C:
			ack := make(chan struct{})
			c.tviewApp.QueueUpdateDraw(func() {
				defer close(ack)
				c.operationUpdateMu.Lock()
				defer c.operationUpdateMu.Unlock()
				if c.operationWork.Load() == work {
					update()
				}
			})
			select {
			case <-ack:
			case <-work.done:
			}
		}
	}
}

func (c *FxxController) cancelOperation() {
	if work := c.operationWork.Load(); work != nil {
		work.canceling = true
		work.cancel()
	}
}

func progressPhase(phase fileops.Phase) string {
	switch phase {
	case fileops.PhaseRename:
		return "Renaming"
	case fileops.PhaseBackup:
		return "Backing up destination"
	case fileops.PhaseCopy, fileops.PhaseStage:
		return "Copying"
	case fileops.PhaseVerify:
		return "Verifying"
	case fileops.PhasePublish:
		return "Publishing"
	case fileops.PhaseRemove:
		return "Removing source"
	case fileops.PhaseRestore:
		return "Restoring original destination"
	case fileops.PhaseCleanup:
		return "Cleaning up"
	default:
		return "Checking paths"
	}
}

func (op fileOperation) refreshResult(destination string, result fileops.Result, err error) error {
	if op.after != nil {
		op.after(destination, result, err)
	}
	if err == nil || result.Changed || len(result.Retained) != 0 {
		return errors.Join(err, op.source.RefreshKeepingSelection(), op.target.RefreshKeepingSelection())
	}
	return err
}
