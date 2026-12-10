package model

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/mushkevych/9ofm/fileops"
)

func openEditorFile(_ fs.FS, path string, limit int64) (*EditorFile, []byte, error) {
	directory, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	f := &EditorFile{path: path, limit: limit, directory: directory}
	f.parent, err = directory.Stat(".")
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	data, snapshot, err := f.readPlan9Snapshot(os.O_RDONLY)
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	f.baseline = snapshot
	if err := fileops.CheckReplaceEntry(path, snapshot.info, f.parent); err != nil {
		f.unavailable = fmt.Errorf("%w: %v", ErrSaveUnsupported, err)
		if err := f.Close(); err != nil {
			return nil, nil, err
		}
	}
	return f, data, nil
}

func (f *EditorFile) readPlan9Snapshot(access int) (data []byte, snapshot editorSnapshot, err error) {
	name := filepath.Base(f.path)
	listed, err := f.directory.Lstat(name)
	if err != nil {
		return nil, snapshot, err
	}
	if err := checkTextFile(listed, f.limit, true); err != nil {
		return nil, snapshot, err
	}
	file, err := f.directory.OpenFile(name, access, 0)
	if err != nil {
		return nil, snapshot, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	before, err := file.Stat()
	if err != nil {
		return nil, snapshot, err
	}
	if !samePlan9Version(listed, before) {
		return nil, snapshot, ErrSaveConflict
	}
	data, err = readTextBytes(file, f.limit)
	if err != nil {
		return nil, snapshot, err
	}
	after, err := file.Stat()
	if err != nil {
		return nil, snapshot, err
	}
	if !samePlan9Version(before, after) {
		return nil, snapshot, ErrSaveConflict
	}
	return data, editorSnapshot{info: after, digest: sha256.Sum256(data)}, nil
}

func samePlan9Version(a, b fs.FileInfo) bool {
	old, now := a.Sys().(*syscall.Dir), b.Sys().(*syscall.Dir)
	return os.SameFile(a, b) && old.Qid == now.Qid && old.Mode == now.Mode &&
		old.Length == now.Length && old.Mtime == now.Mtime &&
		old.Uid == now.Uid && old.Gid == now.Gid && old.Muid == now.Muid
}

func (f *EditorFile) checkPlan9Parent() error {
	parent, err := os.Stat(filepath.Dir(f.path))
	if err != nil || !os.SameFile(f.parent, parent) {
		return fmt.Errorf("%w: parent directory changed", ErrSaveConflict)
	}
	return nil
}

func (f *EditorFile) checkPlan9Original() error {
	if err := f.checkPlan9Parent(); err != nil {
		return err
	}
	if err := fileops.CheckReplaceEntry(f.path, f.baseline.info, f.parent); err != nil {
		return fmt.Errorf("%w: %v", ErrSaveUnsupported, err)
	}
	_, current, err := f.readPlan9Snapshot(os.O_RDWR)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errors.Join(ErrSaveConflict, err)
		}
		return err
	}
	if !samePlan9Version(f.baseline.info, current.info) || f.baseline.digest != current.digest {
		return ErrSaveConflict
	}
	return nil
}

func (f *EditorFile) save(data []byte, write func(*os.File, []byte) (int, error)) (err error) {
	if err := f.checkPlan9Original(); err != nil {
		return err
	}
	journal, err := fileops.RecoveryDirectory()
	if err != nil {
		return err
	}
	name := ".9ofm-save-" + rand.Text()
	path := filepath.Join(filepath.Dir(f.path), name)
	temp, err := f.directory.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	created, err := temp.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("inspect staged save %q: %w", path, err), temp.Close())
	}
	keepStage := false
	defer func() {
		if !keepStage {
			err = errors.Join(err, f.removeStagingFile(name, created))
		}
	}()

	staged, stageErr := f.stagePlan9(temp, data, write)
	if err := errors.Join(stageErr, temp.Close()); err != nil {
		return err
	}
	if err := f.checkPlan9Original(); err != nil {
		return err
	}
	result, replaceErr := fileops.Replace(context.Background(), fileops.ReplaceRequest{
		Request:             fileops.Request{Source: path, Destination: f.path, ExpectedSource: staged},
		ExpectedDestination: f.baseline.info,
		JournalDirectory:    journal,
	})
	keepStage = result.Published || slices.Contains(result.Retained, path)
	if !result.Published {
		return replaceErr
	}
	if err := f.checkPlan9Parent(); err != nil {
		return errors.Join(replaceErr, err)
	}
	_, saved, err := f.readPlan9Snapshot(os.O_RDONLY)
	if err != nil {
		return errors.Join(replaceErr, fmt.Errorf("verify saved file: %w", err))
	}
	if !os.SameFile(staged, saved.info) || !samePlan9SaveMetadata(staged, saved.info) || saved.digest != sha256.Sum256(data) {
		return errors.Join(replaceErr, fmt.Errorf("%w: published file differs from staged save", ErrSaveConflict))
	}
	f.baseline = saved
	if replaceErr != nil {
		return &EditorSaveWarning{Err: replaceErr}
	}
	return nil
}

func (f *EditorFile) stagePlan9(temp *os.File, data []byte, write func(*os.File, []byte) (int, error)) (fs.FileInfo, error) {
	n, err := write(temp, data)
	if err != nil {
		return nil, err
	}
	if n != len(data) {
		return nil, io.ErrShortWrite
	}
	if err := temp.Chmod(f.baseline.info.Mode().Perm()); err != nil {
		return nil, err
	}
	if err := temp.Sync(); err != nil {
		return nil, err
	}
	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	before, err := temp.Stat()
	if err != nil {
		return nil, err
	}
	stagedBytes, err := readTextBytes(temp, f.limit)
	if err != nil {
		return nil, err
	}
	info, err := temp.Stat()
	if err != nil {
		return nil, err
	}
	if !samePlan9Version(before, info) || !slices.Equal(stagedBytes, data) {
		return nil, fmt.Errorf("staged file differs from the edited buffer")
	}
	if !samePlan9SaveMetadata(f.baseline.info, info) {
		return nil, fmt.Errorf("%w: staged file did not retain the original permissions, owner and group", ErrSaveUnsupported)
	}
	return info, nil
}

func samePlan9SaveMetadata(a, b fs.FileInfo) bool {
	old, now := a.Sys().(*syscall.Dir), b.Sys().(*syscall.Dir)
	return old.Mode == now.Mode && old.Uid == now.Uid && old.Gid == now.Gid
}
