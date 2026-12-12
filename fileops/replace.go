package fileops

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

type ReplaceRequest struct {
	Request
	ExpectedDestination os.FileInfo
	JournalDirectory    string
}

// Replace uses an exclusive backup followed by exclusive publication. The
// caller serializes mutations and supplies a private, local journal directory.
func Replace(ctx context.Context, r ReplaceRequest) (Result, error) {
	return replaceWith(ctx, r, movePrimitives{renameNoReplace, io.Copy, preserveMoveMetadata, os.Remove})
}

// CheckReplaceEntry checks whether the file can participate in replacement.
func CheckReplaceEntry(path string, info, parent os.FileInfo) error {
	if err := eligibleMoveSource(path, info, parent); err != nil {
		return err
	}
	return checkReplaceBoundary(path)
}

func replaceWith(ctx context.Context, request ReplaceRequest, ops movePrimitives) (Result, error) {
	r, err := request.Request.validate(ctx)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	r.ExpectedSource = request.ExpectedSource
	if request.ExpectedDestination == nil {
		return Result{}, r.failure(PhaseValidate, errors.New("missing confirmed replacement destination"))
	}
	// Unlike ordinary Move, a replacement confirmation includes the contents'
	// available change indicators as well as both entry identities.
	if err := errors.Join(verifySnapshot(r.Source, request.ExpectedSource),
		verifySnapshot(r.Destination, request.ExpectedDestination)); err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	if os.SameFile(r.ExpectedSource, request.ExpectedDestination) {
		return Result{}, r.failure(PhaseValidate, errors.New("replacement requires two distinct entries"))
	}

	from, err := moveParent(r.Source)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	to, err := moveParent(r.Destination)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	sameParent := os.SameFile(from.info, to.info)
	if runtime.GOOS == "plan9" && sameParent && from.path != to.path {
		return Result{}, r.failure(PhaseValidate, fmt.Errorf("cannot replace across distinct Plan 9 parent paths with the same identity %q and %q: %w",
			from.path, to.path, errors.ErrUnsupported))
	}
	if err := errors.Join(CheckReplaceEntry(r.Source, r.ExpectedSource, from.info),
		CheckReplaceEntry(r.Destination, request.ExpectedDestination, to.info)); err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	x := replacement{
		request: r, from: from, to: to, ops: ops,
		old:      &copyArtifact{path: r.Destination, info: request.ExpectedDestination, parent: to},
		incoming: &copyArtifact{path: r.Source, info: r.ExpectedSource, parent: from},
		created:  copyArtifacts{transfer: ops.transfer},
	}
	if !sameParent {
		prepared, phase, err := prepareMove(ctx, r, to, &x.created, ops)
		if err != nil {
			return x.created.failed(r, phase, err)
		}
		x.incoming, x.digest = prepared.stage, prepared.digest
	}
	if err := x.checkBeforeBackup(ctx); err != nil {
		return x.created.failed(r, PhaseBackup, err)
	}
	x.journal, err = newReplaceJournal(request.JournalDirectory, x)
	if err != nil {
		return x.created.failed(r, PhaseBackup, err)
	}
	return x.run(ctx)
}

type replacement struct {
	request                 Request
	from, to, old, incoming *copyArtifact
	backup                  *copyArtifact
	digest                  []byte
	created                 copyArtifacts
	ops                     movePrimitives
	journal                 replaceJournal
}

func (x *replacement) checkBeforeBackup(ctx context.Context) error {
	return errors.Join(x.from.check(), x.to.check(), verifySnapshot(x.request.Source, x.request.ExpectedSource),
		verifySnapshot(x.old.path, x.old.info), verifySnapshot(x.incoming.path, x.incoming.info),
		checkReplaceBoundary(x.old.path), checkReplaceBoundary(x.incoming.path), ctx.Err())
}

func (x *replacement) run(ctx context.Context) (Result, error) {
	for range 8 {
		backupPath := filepath.Join(x.to.path, ".9ofm-backup-"+rand.Text())
		x.backup = &copyArtifact{path: backupPath, info: x.old.info, parent: x.to}
		if err := errors.Join(x.journal.append("before-backup", backupPath), x.checkBeforeBackup(ctx)); err != nil {
			return x.beforeBackupFailure(err)
		}
		emitProgress(ctx, Progress{Phase: PhaseBackup})
		if err := ctx.Err(); err != nil {
			return x.beforeBackupFailure(err)
		}
		err := x.ops.rename(x.old.path, backupPath)
		if err != nil {
			if x.old.check() == nil && errors.Is(err, fs.ErrExist) && x.backup.check() != nil {
				continue
			}
			if x.old.check() == nil && absent(backupPath) {
				return x.beforeBackupFailure(err)
			}
			return x.recoveryFailure(PhaseBackup, Result{}, err)
		}
		if err := errors.Join(x.backup.check(), x.journal.append("backed-up", backupPath)); err != nil {
			return x.recoveryFailure(PhaseBackup, Result{Changed: true}, err)
		}
		return x.publish(ctx)
	}
	return x.beforeBackupFailure(fmt.Errorf("could not allocate a backup name: %w", fs.ErrExist))
}

func (x *replacement) beforeBackupFailure(err error) (Result, error) {
	result, err := x.created.failed(x.request, PhaseBackup, err)
	return x.finishJournal(result, err)
}

func (x *replacement) publish(ctx context.Context) (Result, error) {
	r := x.request
	result := Result{Changed: true}
	if err := errors.Join(x.journal.append("before-publish", r.Destination), x.backup.check(),
		x.incoming.parent.check(), verifySnapshot(x.incoming.path, x.incoming.info), x.from.check(),
		verifySnapshot(r.Source, r.ExpectedSource), ctx.Err()); err != nil {
		return x.restore(ctx, result, err)
	}
	// Both names refer to the same physical parent for the native fast path.
	target := filepath.Join(x.incoming.parent.path, filepath.Base(r.Destination))
	published := &copyArtifact{path: r.Destination, info: x.incoming.info, parent: x.to}
	emitProgress(ctx, Progress{Phase: PhasePublish})
	if err := ctx.Err(); err != nil {
		return x.restore(ctx, result, err)
	}
	if err := x.ops.rename(x.incoming.path, target); err != nil {
		if x.incoming.check() == nil && absent(r.Destination) {
			return x.restore(ctx, result, err)
		}
		if published.check() == nil {
			result.Published = true
		}
		return x.recoveryFailure(PhasePublish, result, err)
	}
	info, err := inspectPublished(published)
	if err != nil {
		return x.recoveryFailure(PhaseVerify, result, fmt.Errorf("verify replacement after renaming to %q: %w", target, err))
	}
	result.Published = true
	if err := x.journal.append("published", r.Destination); err != nil {
		return x.recoveryFailure(PhasePublish, result, err)
	}

	if x.digest != nil {
		info, err = verifyPublishedMetadata(ctx, published, info, x.digest)
	} else if info.Mode() != x.incoming.info.Mode() || info.Size() != x.incoming.info.Size() {
		err = fmt.Errorf("published entry %q changed during replacement", published.path)
	}
	if err != nil {
		return x.recoveryFailure(PhaseVerify, result, err)
	}
	if x.digest != nil {
		if err := errors.Join(x.journal.append("before-remove-source", r.Source), x.backup.check(),
			x.to.check(), verifySnapshot(published.path, info), x.from.check(),
			verifySnapshot(r.Source, r.ExpectedSource), ctx.Err()); err != nil {
			return x.recoveryFailure(PhaseRemove, result, err)
		}
		emitProgress(ctx, Progress{Phase: PhaseRemove})
		if err := ctx.Err(); err != nil {
			return x.recoveryFailure(PhaseRemove, result, err)
		}
		if err := x.ops.remove(r.Source); err != nil {
			return x.recoveryFailure(PhaseRemove, result, err)
		}
	}
	if err := x.journal.append("source-removed", r.Source); err != nil {
		return x.cleanupWarning(result, err)
	}
	if err := errors.Join(x.journal.append("before-remove-backup", x.backup.path),
		x.to.check(), verifySnapshot(published.path, info), x.backup.check()); err != nil {
		return x.cleanupWarning(result, err)
	}
	emitProgress(ctx, Progress{Phase: PhaseCleanup})
	if err := x.ops.remove(x.backup.path); err != nil {
		return x.cleanupWarning(result, err)
	}
	if err := x.journal.append("completed", r.Destination); err != nil {
		return x.cleanupWarning(result, err)
	}
	return x.finishJournal(result, nil)
}

func (x *replacement) restore(ctx context.Context, result Result, cause error) (Result, error) {
	if err := errors.Join(x.journal.append("before-restore", x.old.path), x.backup.check()); err != nil {
		return x.recoveryFailure(PhaseRestore, result, errors.Join(cause, err))
	}
	emitProgress(ctx, Progress{Phase: PhaseRestore})
	if err := x.ops.rename(x.backup.path, x.old.path); err != nil {
		return x.recoveryFailure(PhaseRestore, result, errors.Join(cause, err))
	}
	if err := errors.Join(x.old.check(), x.journal.append("restored", x.old.path)); err != nil {
		return x.recoveryFailure(PhaseRestore, result, errors.Join(cause, err))
	}
	result, err := x.created.failed(x.request, PhasePublish, fmt.Errorf("replacement stopped; original destination was restored: %w", cause))
	return x.finishJournal(result, err)
}

func (x *replacement) recoveryFailure(phase Phase, result Result, err error) (Result, error) {
	paths := []string{x.journal.path, x.backup.path, x.request.Source, x.request.Destination}
	if x.digest != nil {
		paths = append(paths, x.incoming.path)
	}
	result.Retained = paths
	return result, x.request.failure(phase, fmt.Errorf("replacement incomplete; inspect recovery paths %q: %w", paths, err))
}

func (x *replacement) cleanupWarning(result Result, err error) (Result, error) {
	result.Retained = []string{x.journal.path, x.backup.path}
	return result, x.request.failure(PhaseCleanup, fmt.Errorf("replacement completed; cleanup needs attention at %q and %q: %w", x.journal.path, x.backup.path, err))
}

func (x *replacement) finishJournal(result Result, prior error) (Result, error) {
	if len(result.Retained) != 0 {
		result.Retained = append(result.Retained, x.journal.path)
		return result, errors.Join(prior, fmt.Errorf("replacement recovery record: %q", x.journal.path))
	}
	if err := x.journal.remove(); err != nil {
		result.Retained = []string{x.journal.path}
		return result, errors.Join(prior, x.request.failure(PhaseCleanup, fmt.Errorf("remove recovery record %q: %w", x.journal.path, err)))
	}
	return result, prior
}

func absent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}
