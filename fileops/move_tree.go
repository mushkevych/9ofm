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
	"strings"

	"github.com/mushkevych/9ofm/internal/direntries"
)

type treeEntry struct {
	source   string
	snapshot os.FileInfo
	target   *copyArtifact
}

type treeMove struct {
	ops     movePrimitives
	entries []*treeEntry
	byStage map[string]*treeEntry
	seenDir map[string]string
}

func moveTree(ctx context.Context, r Request, from, to *copyArtifact, ops movePrimitives) (Result, error) {
	if err := errors.Join(eligibleMoveParent(r.Source, r.ExpectedSource), eligibleMoveParent(to.path, to.info),
		checkTreeDestination(r.Source, r.Destination, r.ExpectedSource), checkTreeBoundary(r.Source, to.path)); err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	created := copyArtifacts{transfer: ops.transfer}
	root, err := makeTreeStage(ctx, &created, to)
	if err != nil {
		return created.failed(r, PhaseStage, err)
	}
	tree := treeMove{ops: ops, byStage: make(map[string]*treeEntry), seenDir: make(map[string]string)}
	if err := created.copyDirectory(ctx, r.Source, root, r.ExpectedSource, &tree); err != nil {
		return cleanTree(r, created, PhaseCopy, err)
	}
	if err := errors.Join(from.check(), to.check(), checkTreeBoundary(r.Source, to.path),
		tree.verify(ctx, false), tree.verify(ctx, true)); err != nil {
		return cleanTree(r, created, PhaseVerify, err)
	}
	if err := ctx.Err(); err != nil {
		return cleanTree(r, created, PhasePublish, err)
	}

	stagePath := root.path
	emitProgress(ctx, Progress{Phase: PhasePublish})
	if err := ctx.Err(); err != nil {
		return cleanTree(r, created, PhasePublish, err)
	}
	if err := ops.rename(stagePath, r.Destination); err != nil {
		if root.check() == nil {
			return cleanTree(r, created, PhasePublish, err)
		}
		if checkSource(r.Destination, root.info, os.Lstat) == nil {
			return Result{Changed: true, Published: true}, incompleteMove(r, PhasePublish, err)
		}
		return Result{Retained: []string{stagePath, r.Destination}}, r.failure(PhasePublish,
			fmt.Errorf("tree publication uncertain; inspect %q and %q: %w", stagePath, r.Destination, err))
	}
	result := Result{Changed: true, Published: true}
	for _, e := range tree.entries {
		e.target.path = r.Destination + strings.TrimPrefix(e.target.path, stagePath)
	}
	if err := errors.Join(root.check(), ctx.Err()); err != nil {
		return result, incompleteMove(r, PhaseVerify, err)
	}
	if runtime.GOOS == "plan9" {
		if err := preserveMoveTime(root.path, r.ExpectedSource); err != nil {
			return result, incompleteMove(r, PhaseVerify, err)
		}
	}
	info, err := os.Lstat(root.path)
	if err := checkIdentity(root.path, root.info, info, err); err != nil {
		return result, incompleteMove(r, PhaseVerify, err)
	}
	if info.Mode() != root.info.Mode() || !info.ModTime().Equal(root.info.ModTime()) {
		return result, incompleteMove(r, PhaseVerify, fmt.Errorf("published tree root %q changed", root.path))
	}
	// Native renames may change the root's change indicator.
	root.info = info
	if err := errors.Join(tree.verify(ctx, true), tree.verify(ctx, false),
		checkTreeBoundary(r.Source, to.path)); err != nil {
		return result, incompleteMove(r, PhaseVerify, err)
	}
	return tree.removeSource(ctx, r, from, result)
}

func makeTreeStage(ctx context.Context, created *copyArtifacts, to *copyArtifact) (*copyArtifact, error) {
	for range 8 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root, err := created.makeDirectory(filepath.Join(to.path, ".9ofm-move-"+rand.Text()), to)
		if root != nil || !errors.Is(err, fs.ErrExist) || len(created.uncertain) != 0 {
			return root, err
		}
	}
	return nil, fs.ErrExist
}

func (t *treeMove) add(source string, info os.FileInfo, target *copyArtifact) {
	entry := &treeEntry{source, info, target}
	t.entries = append(t.entries, entry)
	t.byStage[target.path] = entry
	if info.IsDir() {
		t.seenDir[treeIdentity(info)] = source
	}
}

func (t *treeMove) eligible(path string, info, parent os.FileInfo) error {
	if !sameTreeDevice(info, parent) {
		return fmt.Errorf("tree move refuses a mount boundary at %q: %w", path, errors.ErrUnsupported)
	}
	if info.IsDir() {
		if prior := t.seenDir[treeIdentity(info)]; prior != "" {
			return fmt.Errorf("tree move refuses directory aliases %q and %q: %w", path, prior, errors.ErrUnsupported)
		}
		return eligibleMoveParent(path, info)
	}
	return eligibleMoveSource(path, info, parent)
}

func (t *treeMove) copyFile(ctx context.Context, created *copyArtifacts, source, target string, info os.FileInfo, parent *copyArtifact) error {
	r := Request{source, target, info}
	file, _, err := prepareFile(ctx, r, t.ops, func(input io.Reader) (*copyArtifact, int64, error) {
		return created.copyFile(ctx, input, target, 0600, info.Size(), parent)
	})
	if err == nil {
		t.add(source, file.source, file.stage)
	}
	return err
}

func (t *treeMove) setDirectoryTime(dir *copyArtifact) error {
	entry := t.byStage[dir.path]
	if err := preserveMoveTime(dir.path, entry.snapshot); err != nil {
		return err
	}
	info, err := os.Lstat(dir.path)
	if err := checkIdentity(dir.path, dir.info, info, err); err != nil {
		return err
	}
	if info.Mode() != entry.snapshot.Mode() || !info.ModTime().Equal(entry.snapshot.ModTime()) {
		return fmt.Errorf("directory %q did not preserve permissions or modification time", dir.path)
	}
	dir.info = info
	return nil
}

func (t *treeMove) verify(ctx context.Context, destination bool) error {
	children := make(map[string]map[string]os.FileInfo)
	for i, e := range t.entries {
		if i == 0 {
			continue
		}
		path, info := e.source, e.snapshot
		if destination {
			path, info = e.target.path, e.target.info
		}
		parent := filepath.Dir(path)
		if children[parent] == nil {
			children[parent] = make(map[string]os.FileInfo)
		}
		children[parent][filepath.Base(path)] = info
	}
	for i, e := range t.entries {
		emitProgress(ctx, Progress{Phase: PhaseVerify, Files: i, TotalFiles: len(t.entries)})
		if err := ctx.Err(); err != nil {
			return err
		}
		path, info := e.source, e.snapshot
		if destination {
			path, info = e.target.path, e.target.info
		}
		if err := verifySnapshot(path, info); err != nil {
			return err
		}
		if !info.IsDir() {
			continue
		}
		names, err := direntries.Read(localDirectory{os.DirFS(path)}, ".")
		if err != nil {
			return err
		}
		if len(names) != len(children[path]) {
			return fmt.Errorf("tree entries changed in %q", path)
		}
		for _, name := range names {
			expected := children[path][name.Name]
			if expected == nil || !os.SameFile(expected, name.Info) {
				return fmt.Errorf("tree entry changed at %q", filepath.Join(path, name.Name))
			}
		}
	}
	return nil
}

func cleanTree(r Request, created copyArtifacts, phase Phase, cause error) (Result, error) {
	return created.failed(r, phase, errors.Join(cause, created.resetDirectories()))
}

func (t *treeMove) removeSource(ctx context.Context, r Request, from *copyArtifact, result Result) (Result, error) {
	sourceDirs := map[string]*copyArtifact{from.path: from}
	for _, e := range t.entries {
		if e.snapshot.IsDir() {
			sourceDirs[e.source] = &copyArtifact{path: e.source, info: e.snapshot, parent: sourceDirs[filepath.Dir(e.source)]}
		}
	}
	for i := len(t.entries) - 1; i >= 0; i-- {
		e := t.entries[i]
		emitProgress(ctx, Progress{Phase: PhaseRemove, Files: len(result.Removed), TotalFiles: len(t.entries)})
		err := errors.Join(ctx.Err(), sourceDirs[filepath.Dir(e.source)].check(),
			e.target.check(), verifySnapshot(e.target.path, e.target.info))
		if err == nil {
			err = canRemoveTreeEntry(e)
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = t.ops.remove(e.source)
		}
		if err != nil {
			return result, incompleteMove(r, PhaseRemove, fmt.Errorf("removed %d of %d entries; stopped at %q: %w",
				len(result.Removed), len(t.entries), e.source, err))
		}
		result.Removed = append(result.Removed, e.source)
	}
	return result, nil
}

func canRemoveTreeEntry(entry *treeEntry) error {
	if !entry.snapshot.IsDir() {
		return verifySnapshot(entry.source, entry.snapshot)
	}
	// Removing children changes the directory snapshot. Require the same
	// directory and let exclusive non-recursive removal enforce emptiness.
	return checkSource(entry.source, entry.snapshot, os.Lstat)
}

func pathWithin(path, root string) bool {
	return path == root || strings.HasPrefix(path, strings.TrimSuffix(root, string(os.PathSeparator))+string(os.PathSeparator))
}
