package fileops

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var errNativeRelocation = fmt.Errorf("native relocation between directories: %w", errors.ErrUnsupported)

type movePrimitives struct {
	rename   func(string, string) error
	transfer func(io.Writer, io.Reader) (int64, error)
	metadata func(string, os.FileInfo) error
	remove   func(string) error
}

// Move tries exclusive native rename first. An identified relocation limit
// permits a verified copy followed by removal of the source regular file.
func Move(ctx context.Context, r Request) (Result, error) {
	return moveWith(ctx, r, movePrimitives{renameNoReplace, io.Copy, preserveMoveMetadata, os.Remove})
}

func moveWith(ctx context.Context, r Request, ops movePrimitives) (Result, error) {
	r, err := r.validate(ctx)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	if r.Source == r.Destination {
		return Result{}, nil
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
	if info, err := os.Lstat(r.Destination); err == nil {
		if sameParent && os.SameFile(r.ExpectedSource, info) &&
			sameMoveEntry(r, info) {
			return Result{}, nil
		}
		return Result{}, r.failure(PhaseRename, &os.LinkError{Op: "rename", Old: r.Source, New: r.Destination, Err: fs.ErrExist})
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Result{}, r.failure(PhaseValidate, err)
	}

	if runtime.GOOS == "plan9" && sameParent && from.path != to.path {
		// Two unions can report the same first directory and still resolve
		// their children differently. Rewriting the target is unsafe.
		return Result{}, r.failure(PhaseRename, fmt.Errorf("cannot move between distinct paths to the same Plan 9 directory %q and %q: %w",
			from.path, to.path, errors.ErrUnsupported))
	}
	if err := errors.Join(from.check(), to.check(), checkSource(r.Source, r.ExpectedSource, os.Lstat), ctx.Err()); err != nil {
		return Result{}, r.failure(PhaseRename, err)
	}
	target := r.Destination
	if sameParent {
		// A directory alias has the same parent identity, even when the
		// native primitive requires a single spelling for the parent path.
		target = filepath.Join(from.path, filepath.Base(target))
	}
	emitProgress(ctx, Progress{Phase: PhaseRename})
	if err := ctx.Err(); err != nil {
		return Result{}, r.failure(PhaseRename, err)
	}
	err = ops.rename(r.Source, target)
	if err == nil {
		if runtime.GOOS == "plan9" {
			if err := checkSource(r.Destination, r.ExpectedSource, os.Lstat); err != nil {
				return Result{Changed: true}, r.failure(PhaseVerify, fmt.Errorf(
					"rename completed but its destination could not be verified; inspect %q and %q: %w",
					r.Source, r.Destination, err))
			}
		}
		return Result{Changed: true}, nil
	}
	if sameParent || (!errors.Is(err, errNativeRelocation) && !isCrossDevice(err)) {
		return Result{}, r.failure(PhaseRename, err)
	}

	if r.ExpectedSource.IsDir() {
		return moveTree(ctx, r, from, to, ops)
	}
	return moveStaged(ctx, r, from, to, ops)
}

func sameMoveEntry(r Request, destination os.FileInfo) bool {
	sourceName, targetName := filepath.Base(r.Source), filepath.Base(r.Destination)
	if sourceName == targetName || r.ExpectedSource.Name() == destination.Name() {
		return true
	}
	if !strings.EqualFold(sourceName, targetName) {
		return false
	}
	// On a case-insensitive filesystem two spellings can resolve to one
	// name. Two real directory entries can also be hard links to one inode.
	entries, err := os.ReadDir(filepath.Dir(r.Source))
	if err != nil {
		return false
	}
	matches := 0
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), sourceName) {
			info, err := entry.Info()
			if err != nil || !os.SameFile(info, destination) {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

func moveParent(path string) (*copyArtifact, error) {
	parent := filepath.Dir(path)
	info, err := os.Stat(parent)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("move parent %q is not a directory", parent)
	}
	return &copyArtifact{path: parent, info: info, follow: true}, nil
}

func moveStaged(ctx context.Context, r Request, from, to *copyArtifact, ops movePrimitives) (Result, error) {
	if err := eligibleMoveSource(r.Source, r.ExpectedSource, from.info); err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	if err := eligibleMoveParent(to.path, to.info); err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	created := copyArtifacts{transfer: ops.transfer}
	prepared, phase, err := prepareMove(ctx, r, to, &created, ops)
	if err != nil {
		emitProgress(ctx, Progress{Phase: PhaseCleanup})
		return created.failed(r, phase, err)
	}
	stage := prepared.stage
	if err := errors.Join(from.check(), verifySnapshot(r.Source, prepared.source), stage.parent.check(), verifySnapshot(stage.path, stage.info), ctx.Err()); err != nil {
		emitProgress(ctx, Progress{Phase: PhaseCleanup})
		return created.failed(r, PhaseVerify, err)
	}

	emitProgress(ctx, Progress{Phase: PhasePublish})
	if err := ctx.Err(); err != nil {
		emitProgress(ctx, Progress{Phase: PhaseCleanup})
		return created.failed(r, PhasePublish, err)
	}
	err = ops.rename(stage.path, r.Destination)
	if err != nil {
		emitProgress(ctx, Progress{Phase: PhaseCleanup})
		return failedPublication(r, stage, created, err)
	}
	published := &copyArtifact{path: r.Destination, parent: to, info: stage.info}
	partial := Result{Changed: true, Published: true}
	if err := ctx.Err(); err != nil {
		return partial, incompleteMove(r, PhaseRemove, err)
	}
	publishedInfo, err := verifyPublished(ctx, published, prepared.digest)
	if err != nil {
		return partial, r.failure(PhaseVerify, fmt.Errorf(
			"move incomplete; could not verify %q after publication; source %q was kept: %w", r.Destination, r.Source, err))
	}
	if err := errors.Join(to.check(), verifySnapshot(published.path, publishedInfo), from.check(), verifySnapshot(r.Source, prepared.source), ctx.Err()); err != nil {
		return partial, incompleteMove(r, PhaseRemove, err)
	}
	emitProgress(ctx, Progress{Phase: PhaseRemove})
	if err := ctx.Err(); err != nil {
		return partial, incompleteMove(r, PhaseRemove, err)
	}
	if err := ops.remove(r.Source); err != nil {
		return partial, incompleteMove(r, PhaseRemove, err)
	}
	return partial, nil
}

type preparedMove struct {
	stage  *copyArtifact
	source os.FileInfo
	digest []byte
}

func prepareMove(ctx context.Context, r Request, parent *copyArtifact, created *copyArtifacts, ops movePrimitives) (preparedMove, Phase, error) {
	return prepareFile(ctx, r, ops, func(input io.Reader) (*copyArtifact, int64, error) {
		return createMoveStage(ctx, created, input, parent, r.ExpectedSource.Size())
	})
}

func prepareFile(ctx context.Context, r Request, ops movePrimitives, create func(io.Reader) (*copyArtifact, int64, error)) (preparedMove, Phase, error) {
	if err := ctx.Err(); err != nil {
		return preparedMove{}, PhaseStage, err
	}
	input, before, err := openCopySource(r.Source, r.ExpectedSource)
	if err != nil {
		return preparedMove{}, PhaseCopy, err
	}
	if !sameSnapshot(r.ExpectedSource, before) {
		return preparedMove{}, PhaseVerify, errors.Join(changedMoveSource(r.Source), input.Close())
	}
	digest := sha256.New()
	var reader io.Reader = input
	if size := before.Size(); size < math.MaxInt64 && size >= 0 {
		reader = io.LimitReader(input, size+1)
	}
	stage, n, err := create(io.TeeReader(reader, digest))
	if err != nil {
		phase := PhaseStage
		if stage != nil {
			phase = PhaseCopy
		}
		return preparedMove{}, phase, errors.Join(err, input.Close())
	}
	after, statErr := input.Stat()
	if err := errors.Join(statErr, input.Close()); err != nil {
		return preparedMove{}, PhaseCopy, err
	}
	if !sameSnapshot(before, after) || n != before.Size() {
		return preparedMove{}, PhaseVerify, changedMoveSource(r.Source)
	}
	sum := digest.Sum(nil)
	verified, err := verifyStageContents(ctx, stage, before, sum, ops.metadata)
	if err != nil {
		return preparedMove{}, PhaseVerify, err
	}
	stage.info = verified
	return preparedMove{stage, before, sum}, "", nil
}

func createMoveStage(ctx context.Context, created *copyArtifacts, input io.Reader, parent *copyArtifact, size int64) (*copyArtifact, int64, error) {
	for range 8 {
		name := ".9ofm-move-" + rand.Text()
		path := filepath.Join(parent.path, name)
		stage, n, err := created.copyFile(ctx, input, path, 0600, size, parent)
		if stage != nil || err == nil || len(created.uncertain) != 0 {
			return stage, n, err
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
			created.uncertain = append(created.uncertain, path)
			err = fmt.Errorf("move staging creation uncertain; inspect %q: %w", path, err)
		}
		return nil, n, err
	}
	return nil, 0, fmt.Errorf("allocate an exclusive move staging file in %q: %w", parent.path, fs.ErrExist)
}

func verifyStageContents(ctx context.Context, stage *copyArtifact, source os.FileInfo, digest []byte, setMetadata func(string, os.FileInfo) error) (os.FileInfo, error) {
	emitProgress(ctx, Progress{Phase: PhaseVerify})
	if err := errors.Join(stage.check(), ctx.Err()); err != nil {
		return nil, err
	}
	file, _, err := openCopySource(stage.path, stage.info)
	if err != nil {
		return nil, err
	}
	// Keep the read handle open while applying potentially restrictive modes.
	if err := setMetadata(stage.path, source); err != nil {
		return nil, errors.Join(fmt.Errorf("preserve permissions and modification time on %q: %w", stage.path, err), file.Close())
	}
	before, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	hash := sha256.New()
	n, readErr := io.Copy(hash, io.LimitReader(canceledReader{ctx, file}, source.Size()))
	after, statErr := file.Stat()
	if err := errors.Join(readErr, statErr, file.Close()); err != nil {
		return nil, err
	}
	if n != source.Size() || !sameSnapshot(before, after) || !bytes.Equal(digest, hash.Sum(nil)) {
		return nil, fmt.Errorf("staged file %q failed content verification", stage.path)
	}
	if !sameMoveMetadata(source, after) {
		return nil, fmt.Errorf("staged file %q did not preserve length, permissions or modification time", stage.path)
	}
	return after, stage.check()
}

func preserveMoveMetadata(path string, source os.FileInfo) error {
	if err := os.Chmod(path, source.Mode().Perm()); err != nil {
		return err
	}
	return preserveMoveTime(path, source)
}

func preserveMoveTime(path string, source os.FileInfo) error {
	return os.Chtimes(path, time.Time{}, source.ModTime())
}

func inspectPublished(published *copyArtifact) (os.FileInfo, error) {
	if err := published.parent.check(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(published.path)
	if err := checkIdentity(published.path, published.info, info, err); err != nil {
		return nil, err
	}
	return info, nil
}

func verifyPublished(ctx context.Context, published *copyArtifact, digest []byte) (os.FileInfo, error) {
	info, err := inspectPublished(published)
	if err != nil {
		return nil, err
	}
	if sameMoveMetadata(published.info, info) {
		return info, nil
	}
	if runtime.GOOS == "plan9" && published.info.Size() == info.Size() && published.info.Mode() == info.Mode() {
		// Some 9P servers advance mtime during a name-only wstat. Restore
		// it and verify the bytes again before allowing source removal.
		return verifyStageContents(ctx, published, published.info, digest, preserveMoveTime)
	}
	return nil, fmt.Errorf("published file %q changed during publication", published.path)
}

func failedPublication(r Request, stage *copyArtifact, created copyArtifacts, err error) (Result, error) {
	if stage.check() == nil && (errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrPermission)) {
		return created.failed(r, PhasePublish, err)
	}
	published := &copyArtifact{path: r.Destination, parent: stage.parent, info: stage.info}
	if _, verifyErr := inspectPublished(published); verifyErr == nil {
		return Result{Changed: true, Published: true}, incompleteMove(r, PhasePublish, err)
	}
	// An unclassified failure can arrive after the server has acted. Clean up
	// only when the original stage still verifies and publication is ruled out.
	if stage.check() == nil {
		info, statErr := os.Lstat(r.Destination)
		if errors.Is(statErr, fs.ErrNotExist) || (statErr == nil && !os.SameFile(stage.info, info)) {
			return created.failed(r, PhasePublish, err)
		}
	}
	return Result{Retained: []string{stage.path, r.Destination}}, r.failure(PhasePublish,
		fmt.Errorf("move publication uncertain; source was kept; inspect %q and %q: %w", stage.path, r.Destination, err))
}

func incompleteMove(r Request, phase Phase, err error) error {
	return r.failure(phase, fmt.Errorf("move incomplete; destination %q was published and source %q was not confirmed removed: %w", r.Destination, r.Source, err))
}

func verifySnapshot(path string, expected os.FileInfo) error {
	current, err := os.Lstat(path)
	if err := checkIdentity(path, expected, current, err); err != nil {
		return err
	}
	if !sameSnapshot(expected, current) {
		return changedMoveSource(path)
	}
	return nil
}

func changedMoveSource(path string) error {
	return fmt.Errorf("file %q changed during the move", path)
}

func sameMoveMetadata(a, b os.FileInfo) bool {
	return a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func sameSnapshot(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && sameMoveMetadata(a, b) && sameChangeIndicators(a, b)
}
