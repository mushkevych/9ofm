//go:build darwin || linux

package model

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func openEditorFile(_ fs.FS, path string, limit int64) (*EditorFile, []byte, error) {
	directory, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	editor := &EditorFile{path: path, limit: limit, directory: directory}
	data, snapshot, unavailable, err := editor.readSnapshot(os.O_RDONLY)
	if err != nil {
		return nil, nil, errors.Join(err, editor.Close())
	}
	editor.baseline = snapshot
	editor.unavailable = unavailable
	if unavailable != nil {
		if err := editor.Close(); err != nil {
			return nil, nil, err
		}
	}
	return editor, data, nil
}

func (f *EditorFile) readSnapshot(access int) (data []byte, snapshot editorSnapshot, unavailable, err error) {
	name := filepath.Base(f.path)
	listed, err := f.directory.Lstat(name)
	if err != nil {
		return nil, snapshot, nil, err
	}
	if err := checkTextFile(listed, f.limit, true); err != nil {
		return nil, snapshot, nil, err
	}
	file, err := f.directory.OpenFile(name, access|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, snapshot, nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	before, err := file.Stat()
	if err != nil {
		return nil, snapshot, nil, err
	}
	if !sameFileVersion(listed, before) {
		return nil, snapshot, nil, ErrSaveConflict
	}
	data, err = readTextBytes(file, f.limit)
	if err != nil {
		return nil, snapshot, nil, err
	}
	provenance, unavailable := replacementMetadata(file, before)
	after, err := file.Stat()
	if err != nil {
		return nil, snapshot, nil, err
	}
	if !sameFileVersion(before, after) {
		return nil, snapshot, nil, ErrSaveConflict
	}
	return data, editorSnapshot{info: after, digest: sha256.Sum256(data), provenance: provenance}, unavailable, nil
}

func sameFileVersion(a, b fs.FileInfo) bool {
	as, bs := a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t)
	return os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() &&
		a.ModTime().Equal(b.ModTime()) && as.Uid == bs.Uid && as.Gid == bs.Gid && as.Nlink == bs.Nlink
}

func (f *EditorFile) checkOriginal() error {
	bound, err := f.directory.Stat(".")
	if err != nil {
		return err
	}
	currentDir, err := os.Stat(filepath.Dir(f.path))
	if err != nil || !os.SameFile(bound, currentDir) {
		return fmt.Errorf("%w: parent directory changed", ErrSaveConflict)
	}
	_, current, unavailable, err := f.readSnapshot(os.O_RDWR)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %v", ErrSaveConflict, err)
		}
		return err
	}
	if !sameFileVersion(current.info, f.baseline.info) || current.digest != f.baseline.digest ||
		!bytes.Equal(current.provenance, f.baseline.provenance) {
		return ErrSaveConflict
	}
	return unavailable
}

func (f *EditorFile) save(data []byte, write func(*os.File, []byte) (int, error)) (err error) {
	if err := f.checkOriginal(); err != nil {
		return err
	}

	tempName := ".9ofm-save-" + rand.Text()
	temp, err := f.directory.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	created, err := temp.Stat()
	if err != nil {
		return errors.Join(err, temp.Close())
	}
	replaced := false
	defer func() {
		if !replaced {
			err = errors.Join(err, f.removeStagingFile(tempName, created))
		}
	}()

	staged, stageErr := f.stage(temp, data, write)
	if err := errors.Join(stageErr, temp.Close()); err != nil {
		return err
	}
	if err := f.checkOriginal(); err != nil {
		return err
	}
	listedTemp, err := f.directory.Lstat(tempName)
	if err != nil {
		return err
	}
	if !sameFileVersion(staged.info, listedTemp) {
		return fmt.Errorf("temporary file changed before replacement")
	}
	if err := f.directory.Rename(tempName, filepath.Base(f.path)); err != nil {
		return err
	}
	replaced = true
	f.baseline = staged
	return nil
}

func (f *EditorFile) removeStagingFile(name string, created fs.FileInfo) error {
	info, err := f.directory.Lstat(name)
	if err == nil && os.SameFile(info, created) {
		err = f.directory.Remove(name)
	}
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("remove temporary file: %w", err)
}

func (f *EditorFile) stage(temp *os.File, data []byte, write func(*os.File, []byte) (int, error)) (editorSnapshot, error) {
	n, err := write(temp, data)
	if err != nil {
		return editorSnapshot{}, err
	}
	if n != len(data) {
		return editorSnapshot{}, io.ErrShortWrite
	}
	info, err := temp.Stat()
	if err != nil {
		return editorSnapshot{}, err
	}
	original, staged := f.baseline.info.Sys().(*syscall.Stat_t), info.Sys().(*syscall.Stat_t)
	if original.Uid != staged.Uid || original.Gid != staged.Gid {
		if err := temp.Chown(int(original.Uid), int(original.Gid)); err != nil {
			return editorSnapshot{}, err
		}
	}
	if err := temp.Chmod(f.baseline.info.Mode().Perm()); err != nil {
		return editorSnapshot{}, err
	}
	if err := applyReplacementMetadata(temp, f.baseline.provenance); err != nil {
		return editorSnapshot{}, err
	}
	if err := temp.Sync(); err != nil {
		return editorSnapshot{}, err
	}
	info, err = temp.Stat()
	if err != nil {
		return editorSnapshot{}, err
	}
	provenance, err := replacementMetadata(temp, info)
	if err != nil {
		return editorSnapshot{}, err
	}
	current := info.Sys().(*syscall.Stat_t)
	if info.Mode() != f.baseline.info.Mode() || current.Uid != original.Uid || current.Gid != original.Gid ||
		!bytes.Equal(provenance, f.baseline.provenance) {
		return editorSnapshot{}, fmt.Errorf("temporary file did not retain the original permissions and metadata")
	}
	return editorSnapshot{info: info, digest: sha256.Sum256(data), provenance: provenance}, nil
}

func checkReplacementMode(info fs.FileInfo) error {
	if info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return fmt.Errorf("%w for files with multiple hard links", ErrSaveUnsupported)
	}
	if info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return fmt.Errorf("%w for files with special permission bits", ErrSaveUnsupported)
	}
	return nil
}
