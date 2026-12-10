package fileops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func eligibleMoveSource(path string, file, parent os.FileInfo) error {
	if err := eligibleMoveParent(filepath.Dir(path), parent); err != nil {
		return err
	}
	entry, entryOK := file.Sys().(*syscall.Dir)
	dir, dirOK := parent.Sys().(*syscall.Dir)
	// Require an ordinary entry on the same mount as its parent. A
	// separately bound or mounted file can denote an unrelated service.
	if !entryOK || !dirOK || entry.Type != dir.Type || entry.Dev != dir.Dev ||
		entry.Qid.Type != syscall.QTFILE || entry.Mode&^uint32(0777) != 0 {
		return fmt.Errorf("cross-directory move requires an ordinary file on its parent mount at %q: %w", path, errors.ErrUnsupported)
	}
	switch filepath.Base(path) {
	case "ctl", "data", "event", "status", "cons", "clone":
		return fmt.Errorf("cross-directory move refuses a possible 9P control file at %q: %w", path, errors.ErrUnsupported)
	}
	return nil
}

func checkReplaceBoundary(path string) error {
	path = filepath.Clean(path)
	return checkNamespaceMounts(func(_, _, target, _ string) error {
		if path == target {
			return fmt.Errorf("replacement refuses a file bind or mount at %q: %w", path, errors.ErrUnsupported)
		}
		return nil
	})
}

func eligibleMoveParent(path string, info os.FileInfo) error {
	entry, ok := info.Sys().(*syscall.Dir)
	if !ok || entry.Type != 'M' || entry.Qid.Type != syscall.QTDIR {
		return fmt.Errorf("cross-directory move requires a mounted filesystem directory at %q: %w", path, errors.ErrUnsupported)
	}
	// Standard synthetic namespaces and their device paths cannot be
	// treated as storage, even if a server reports regular-file modes.
	for _, root := range []string{"/dev", "/env", "/fd", "/mnt", "/net", "/net.alt", "/proc", "/srv", "/shr"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return fmt.Errorf("cross-directory move refuses the synthetic namespace at %q: %w", path, errors.ErrUnsupported)
		}
	}
	return nil
}

func sameChangeIndicators(a, b os.FileInfo) bool {
	old, now := a.Sys().(*syscall.Dir), b.Sys().(*syscall.Dir)
	return old.Qid.Vers == now.Qid.Vers && old.Mode == now.Mode &&
		old.Uid == now.Uid && old.Gid == now.Gid && old.Muid == now.Muid
}
