package fileops

import (
	"context"
	"io"
	"time"
)

// Progress reports bytes for the current file and counts for a tree when known.
type Progress struct {
	Phase        Phase
	Bytes, Total int64
	Files        int
	TotalFiles   int
}

type progressKey struct{}

// WithProgress installs an observer called on the operation's worker.
func WithProgress(ctx context.Context, observe func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, observe)
}

func emitProgress(ctx context.Context, progress Progress) {
	if observe, ok := ctx.Value(progressKey{}).(func(Progress)); ok && observe != nil {
		observe(progress)
	}
}

type transferProgress struct {
	ctx      context.Context
	dest     io.Writer
	progress Progress
	last     time.Time
}

func (p *transferProgress) Write(data []byte) (int, error) {
	n, err := p.dest.Write(data)
	p.progress.Bytes += int64(n)
	now := time.Now()
	if now.Sub(p.last) >= 100*time.Millisecond {
		p.last = now
		emitProgress(p.ctx, p.progress)
	}
	return n, err
}

func trackedTransfer(ctx context.Context, dest io.Writer, size int64) io.Writer {
	if ctx.Value(progressKey{}) == nil {
		return dest
	}
	return &transferProgress{ctx: ctx, dest: dest, progress: Progress{Phase: PhaseCopy, Total: size}}
}
