package fileops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mushkevych/9ofm/internal/direntries"
)

// Copy copies a regular file or directory to a new destination.
func Copy(ctx context.Context, r Request) (Result, error) {
	return copyWith(ctx, r, io.Copy)
}

func copyWith(ctx context.Context, r Request, transfer func(io.Writer, io.Reader) (int64, error)) (Result, error) {
	r, err := r.validate(ctx)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	created := copyArtifacts{transfer: transfer}
	emitProgress(ctx, Progress{Phase: PhaseCopy})
	err = created.copy(ctx, r.Source, r.Destination, r.ExpectedSource)
	if err == nil {
		return Result{Changed: true}, nil
	}
	emitProgress(ctx, Progress{Phase: PhaseCleanup})
	return created.failed(r, PhaseCopy, err)
}

func (created copyArtifacts) failed(r Request, phase Phase, err error) (Result, error) {
	result := Result{Retained: created.uncertain}
	err = r.failure(phase, err)
	retained, cleanupErr := created.remove()
	result.Retained = append(result.Retained, retained...)
	if cleanupErr != nil {
		err = errors.Join(err, r.failure(PhaseCleanup, fmt.Errorf("removing incomplete copy: %w", cleanupErr)))
	}
	return result, err
}

func (created *copyArtifacts) copy(ctx context.Context, source, destination string, info os.FileInfo) error {
	if !info.IsDir() {
		return created.copyRegularFile(ctx, source, destination, info, nil)
	}

	return created.copyTree(ctx, source, destination, info)
}

func (created *copyArtifacts) copyTree(ctx context.Context, source, destination string, info os.FileInfo) error {
	if _, err := os.Lstat(destination); err == nil {
		return &os.PathError{Op: "copy", Path: destination, Err: fs.ErrExist}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := checkTreeDestination(source, destination, info); err != nil {
		return err
	}
	parent, err := moveParent(destination)
	if err != nil {
		return err
	}
	root, err := makeTreeStage(ctx, created, parent)
	if err != nil {
		return err
	}
	if err := created.copyDirectory(ctx, source, root, info, nil); err != nil {
		return err
	}
	if err := errors.Join(root.check(), ctx.Err()); err != nil {
		return errors.Join(err, created.resetDirectories())
	}
	emitProgress(ctx, Progress{Phase: PhasePublish})
	if err := ctx.Err(); err != nil {
		return errors.Join(err, created.resetDirectories())
	}
	if err := renameNoReplace(root.path, destination); err != nil {
		if root.check() != nil {
			// Publication may have happened. Never remove an unverified path.
			created.uncertain = append(created.uncertain, root.path, destination)
			created.entries = nil
			return fmt.Errorf("copy publication uncertain; inspect %q and %q: %w", root.path, destination, err)
		}
		return errors.Join(err, created.resetDirectories())
	}
	if err := checkSource(destination, root.info, os.Lstat); err != nil {
		created.entries = nil
		created.uncertain = append(created.uncertain, destination)
		return fmt.Errorf("verify copied directory %q: %w", destination, err)
	}
	return nil
}

func (created copyArtifacts) resetDirectories() error {
	var err error
	for _, artifact := range created.entries {
		if artifact.info.IsDir() && artifact.check() == nil {
			err = errors.Join(err, os.Chmod(artifact.path, 0700))
		}
	}
	return err
}

func checkTreeDestination(source, destination string, info os.FileInfo) error {
	for dir := filepath.Dir(destination); ; dir = filepath.Dir(dir) {
		ancestor, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if os.SameFile(info, ancestor) {
			return fmt.Errorf("cannot copy %q into itself", source)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}

	return nil
}

type copyArtifact struct {
	path   string
	info   os.FileInfo
	parent *copyArtifact
	follow bool
}

type copyArtifacts struct {
	entries   []*copyArtifact
	uncertain []string
	transfer  func(io.Writer, io.Reader) (int64, error)
}

func (created *copyArtifacts) add(path string, info os.FileInfo, parent *copyArtifact) *copyArtifact {
	artifact := &copyArtifact{path: path, info: info, parent: parent}
	created.entries = append(created.entries, artifact)
	return artifact
}

func (created *copyArtifacts) makeDirectory(path string, parent *copyArtifact) (*copyArtifact, error) {
	if parent != nil {
		if err := parent.check(); err != nil {
			return nil, err
		}
	}
	info, made, err := makeCopyDirectory(path)
	if info == nil {
		if made {
			created.uncertain = append(created.uncertain, path)
			err = fmt.Errorf("check created directory %q: %w", path, err)
		}
		return nil, err
	}
	return created.add(path, info, parent), err
}

func (artifact *copyArtifact) check() error {
	if artifact.parent != nil {
		if err := artifact.parent.check(); err != nil {
			return err
		}
	}
	stat := os.Lstat
	if artifact.follow {
		stat = os.Stat
	}
	info, err := stat(artifact.path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, artifact.info) {
		return fmt.Errorf("copy destination %q has been replaced", artifact.path)
	}
	return nil
}

func (created copyArtifacts) remove() ([]string, error) {
	var retained []string
	var cleanupErr error
	for i := len(created.entries) - 1; i >= 0; i-- {
		artifact := created.entries[i]
		err := artifact.check()
		if err == nil {
			err = os.Remove(artifact.path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			retained = append(retained, artifact.path)
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return retained, cleanupErr
}

func (created *copyArtifacts) copyDirectory(ctx context.Context, source string, destination *copyArtifact, sourceInfo os.FileInfo, tree *treeMove) error {
	var directories []copiedDirectory
	var copyEntries func(string, *copyArtifact, os.FileInfo, []os.FileInfo) error
	copyEntries = func(from string, to *copyArtifact, info os.FileInfo, parents []os.FileInfo) error {
		if err := checkSource(from, info, os.Lstat); err != nil {
			return err
		}
		directories = append(directories, copiedDirectory{to, info.Mode().Perm()})
		if tree != nil {
			tree.add(from, info, to)
		}
		parents = append(parents, info)

		entries, err := direntries.Read(localDirectory{os.DirFS(from)}, ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			child := filepath.Join(from, entry.Name)
			target := filepath.Join(to.path, entry.Name)
			childInfo := entry.Info
			if tree != nil {
				if err := tree.eligible(child, childInfo, info); err != nil {
					return err
				}
				if !childInfo.IsDir() {
					if err := tree.copyFile(ctx, created, child, target, childInfo, to); err != nil {
						return err
					}
					continue
				}
			}
			info := childInfo
			if !info.IsDir() {
				if err := created.copyRegularFile(ctx, child, target, info, to); err != nil {
					return err
				}
				continue
			}
			if os.SameFile(info, destination.info) {
				return fmt.Errorf("copy of %q reaches its destination through %q", source, child)
			}
			for _, parent := range parents {
				if os.SameFile(info, parent) {
					return fmt.Errorf("directory cycle at %q", child)
				}
			}
			next, err := created.makeDirectory(target, to)
			if err != nil {
				return err
			}
			if err := copyEntries(child, next, info, parents); err != nil {
				return err
			}
		}
		return nil
	}
	if err := copyEntries(source, destination, sourceInfo, nil); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// Apply source permissions only after the tree is complete, children first.
	for i := len(directories) - 1; i >= 0; i-- {
		dir := directories[i]
		err := dir.chmod(dir.mode)
		if err == nil && tree != nil {
			err = tree.setDirectoryTime(dir.artifact)
		}
		if err != nil {
			err = errors.Join(err, dir.chmod(0700))
			// Restore access to directories already changed so the caller can clean up.
			for j := i + 1; j < len(directories); j++ {
				if restoreErr := directories[j].chmod(0700); restoreErr != nil {
					err = errors.Join(err, restoreErr)
				}
			}
			return err
		}
	}
	return nil
}

type copiedDirectory struct {
	artifact *copyArtifact
	mode     os.FileMode
}

func (dir copiedDirectory) chmod(mode os.FileMode) error {
	if err := dir.artifact.check(); err != nil {
		return err
	}
	return os.Chmod(dir.artifact.path, mode)
}

func (created *copyArtifacts) copyRegularFile(ctx context.Context, source, destination string, expected os.FileInfo, parent *copyArtifact) error {
	if !expected.Mode().IsRegular() {
		return fmt.Errorf("cannot copy %q with mode %s", source, expected.Mode())
	}
	input, _, err := openCopySource(source, expected)
	if err != nil {
		return err
	}
	defer input.Close()
	_, _, err = created.copyFile(ctx, input, destination, expected.Mode().Perm(), expected.Size(), parent)
	return err
}

func openCopySource(path string, expected os.FileInfo) (*os.File, os.FileInfo, error) {
	input, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := input.Stat()
	if err := checkIdentity(path, expected, info, err); err != nil {
		return nil, nil, errors.Join(err, input.Close())
	}
	return input, info, nil
}

func (created *copyArtifacts) copyFile(ctx context.Context, input io.Reader, destination string, mode os.FileMode, size int64, parent *copyArtifact) (*copyArtifact, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if parent != nil {
		if err := parent.check(); err != nil {
			return nil, 0, err
		}
	}
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return nil, 0, err
	}
	info, err := output.Stat()
	if err != nil {
		created.uncertain = append(created.uncertain, destination)
		return nil, 0, errors.Join(fmt.Errorf("check created file %q: %w", destination, err), output.Close())
	}
	artifact := created.add(destination, info, parent)
	emitProgress(ctx, Progress{Phase: PhaseCopy, Total: size})
	n, err := created.transfer(trackedTransfer(ctx, output, size), canceledReader{ctx, input})
	emitProgress(ctx, Progress{Phase: PhaseCopy, Bytes: n, Total: size})
	return artifact, n, errors.Join(err, output.Close())
}

type localDirectory struct{ fs.FS }

func (d localDirectory) Lstat(name string) (fs.FileInfo, error)     { return fs.Lstat(d.FS, name) }
func (d localDirectory) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(d.FS, name) }

type canceledReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r canceledReader) Read(buf []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buf)
}
