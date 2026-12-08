package fileops

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func checkTreeBoundary(source, _ string) error {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return fmt.Errorf("inspect mount boundaries: %w", err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			return fmt.Errorf("invalid mount info record")
		}
		target, err := strconv.Unquote(`"` + strings.ReplaceAll(fields[4], `"`, `\"`) + `"`)
		if err != nil {
			return fmt.Errorf("decode mount path: %w", err)
		}
		if pathWithin(target, source) {
			return fmt.Errorf("tree move refuses a mount boundary at %q", target)
		}
	}
	return nil
}
