// Package fileops implements exclusive local filesystem operations.
package fileops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

type Request struct {
	Source, Destination string
	// ExpectedSource is the Lstat identity captured before confirmation.
	ExpectedSource os.FileInfo
}

type Result struct {
	// Changed reports a mutation visible at the source or destination.
	Changed bool
	// Published reports that a staged move reached the destination.
	Published bool
	// Removed lists source paths removed during a recursive move.
	Removed []string
	// Retained contains destination paths that may still hold incomplete copy
	// artifacts after an error. Ownership of an uncertain path is not assumed.
	Retained []string
}

type Phase string

const (
	PhaseValidate Phase = "validate"
	PhaseRename   Phase = "rename"
	PhaseCopy     Phase = "copy"
	PhaseCleanup  Phase = "cleanup"
	PhaseBackup   Phase = "backup"
	PhaseRestore  Phase = "restore"
	PhaseStage    Phase = "stage"
	PhaseVerify   Phase = "verify"
	PhasePublish  Phase = "publish"
	PhaseRemove   Phase = "remove"
)

type ErrorKind string

const (
	Other       ErrorKind = "other"
	Collision   ErrorKind = "collision"
	Unsupported ErrorKind = "unsupported"
	CrossDevice ErrorKind = "cross-device"
	Permission  ErrorKind = "permission"
)

type OperationError struct {
	Phase               Phase
	Kind                ErrorKind
	Source, Destination string
	Err                 error
}

func (e *OperationError) Error() string { return e.Err.Error() }
func (e *OperationError) Unwrap() error { return e.Err }

func (r Request) failure(phase Phase, err error) error {
	kind := Other
	switch {
	case errors.Is(err, fs.ErrExist):
		kind = Collision
	case errors.Is(err, fs.ErrPermission):
		kind = Permission
	case errors.Is(err, errors.ErrUnsupported):
		kind = Unsupported
	case isCrossDevice(err):
		kind = CrossDevice
	}
	return &OperationError{phase, kind, r.Source, r.Destination, err}
}

func (r Request) validate(ctx context.Context) (Request, error) {
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if !filepath.IsAbs(r.Source) || !filepath.IsAbs(r.Destination) {
		return r, fmt.Errorf("file operations need absolute source and destination paths")
	}
	r.Source, r.Destination = filepath.Clean(r.Source), filepath.Clean(r.Destination)
	if r.ExpectedSource == nil {
		return r, fmt.Errorf("missing identity for operation source %q", r.Source)
	}
	current, err := os.Lstat(r.Source)
	if err := checkIdentity(r.Source, r.ExpectedSource, current, err); err != nil {
		return r, err
	}
	r.ExpectedSource = current
	return r, nil
}

// Path-based identity checks narrow the race window. An external process can
// still change the entry or namespace between a check and the next syscall.
func checkSource(path string, expected os.FileInfo, stat func(string) (os.FileInfo, error)) error {
	current, err := stat(path)
	return checkIdentity(path, expected, current, err)
}

func checkIdentity(path string, expected, current os.FileInfo, err error) error {
	if err != nil {
		return fmt.Errorf("recheck operation source: %w", err)
	}
	if !os.SameFile(expected, current) {
		return fmt.Errorf("the operation source %q has been replaced", path)
	}
	return nil
}

// Rename changes a path without replacing an existing destination.
func Rename(ctx context.Context, r Request) (Result, error) {
	return rename(ctx, r, renameNoReplace)
}

func rename(ctx context.Context, r Request, mutate func(string, string) error) (Result, error) {
	r, err := r.validate(ctx)
	if err != nil {
		return Result{}, r.failure(PhaseValidate, err)
	}
	if r.Source == r.Destination {
		return Result{}, nil
	}
	if err := ctx.Err(); err != nil {
		return Result{}, r.failure(PhaseRename, err)
	}
	if err := mutate(r.Source, r.Destination); err != nil {
		return Result{}, r.failure(PhaseRename, err)
	}
	return verifyNativeRename(r)
}

func verifyNativeRename(r Request) (Result, error) {
	if runtime.GOOS == "plan9" {
		if err := checkSource(r.Destination, r.ExpectedSource, os.Lstat); err != nil {
			return Result{Changed: true}, r.failure(PhaseVerify, fmt.Errorf(
				"rename completed but its destination could not be verified; inspect %q and %q: %w",
				r.Source, r.Destination, err))
		}
	}
	return Result{Changed: true}, nil
}

// Remove deletes a file or empty directory after checking its captured identity.
func Remove(ctx context.Context, source string, expected os.FileInfo) (Result, error) {
	request := Request{Source: source, ExpectedSource: expected}
	if err := ctx.Err(); err != nil {
		return Result{}, request.failure(PhaseValidate, err)
	}
	if !filepath.IsAbs(source) || expected == nil || filepath.Clean(source) == string(os.PathSeparator) {
		return Result{}, request.failure(PhaseValidate, fmt.Errorf("invalid remove source %q", source))
	}
	emitProgress(ctx, Progress{Phase: PhaseRemove})
	if err := checkSource(source, expected, os.Lstat); err != nil {
		return Result{}, request.failure(PhaseValidate, err)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, request.failure(PhaseRemove, err)
	}
	if err := os.Remove(source); err != nil {
		return Result{}, request.failure(PhaseRemove, err)
	}
	return Result{Changed: true}, nil
}
