package fileops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mushkevych/9ofm/internal/rcwords"
)

func treeIdentity(info os.FileInfo) string {
	d := info.Sys().(*syscall.Dir)
	return fmt.Sprintf("%d:%d:%d", d.Type, d.Dev, d.Qid.Path)
}

func sameTreeDevice(a, b os.FileInfo) bool {
	entry, parent := a.Sys().(*syscall.Dir), b.Sys().(*syscall.Dir)
	return entry.Type == parent.Type && entry.Dev == parent.Dev
}

func checkTreeBoundary(source, destinationParent string) error {
	return checkNamespaceMounts(func(kind, origin, target, flags string) error {
		// The process root is commonly a union on 9front. A tree rooted
		// below it must still stay on one device and clear every deeper
		// namespace boundary.
		if target == "/" && source != "/" {
			return nil
		}
		insideSource := pathWithin(target, source)
		overlaps := pathWithin(source, target) || pathWithin(destinationParent, target)
		ambiguous := strings.ContainsAny(flags, "ab") ||
			(kind == "bind" && filepath.Clean(origin) != target)
		if insideSource || (overlaps && ambiguous) {
			return fmt.Errorf("tree move refuses a bind, union or mount boundary at %q", target)
		}
		return nil
	})
}

func checkNamespaceMounts(check func(kind, source, target, flags string) error) error {
	path := fmt.Sprintf("/proc/%d/ns", os.Getpid())
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("inspect mount boundaries in %q: %w", path, err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		args, err := rcwords.Split(line)
		if err != nil {
			return err
		}
		if len(args) == 0 || args[0].Text == "cd" {
			continue
		}
		kind := args[0].Text
		if kind != "bind" && kind != "mount" {
			return fmt.Errorf("unrecognized namespace record %q", line)
		}
		args = args[1:]
		var flags string
		for len(args) > 0 && !args[0].Quoted && strings.HasPrefix(args[0].Text, "-") {
			flags += args[0].Text
			args = args[1:]
		}
		if len(args) < 2 || !filepath.IsAbs(args[1].Text) {
			return fmt.Errorf("cannot resolve namespace record %q", line)
		}
		if err := check(kind, args[0].Text, filepath.Clean(args[1].Text), flags); err != nil {
			return err
		}
	}
	return nil
}
