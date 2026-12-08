package commander

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

type processIdentity struct {
	pid string
	qid syscall.Qid
	dev uint32
	typ uint16
}

func namespaceProcessIdentity(pid string, info os.FileInfo) processIdentity {
	dir := info.Sys().(*syscall.Dir)
	return processIdentity{pid: pid, qid: dir.Qid, dev: dir.Dev, typ: dir.Type}
}

func (p processIdentity) validate() error {
	current, err := os.Stat("/proc/" + p.pid)
	if err != nil {
		return fmt.Errorf("verify PID %s: %w", p.pid, err)
	}
	if p != namespaceProcessIdentity(p.pid, current) {
		return fmt.Errorf("PID %s now belongs to a different process", p.pid)
	}
	return nil
}

type namespaceProcess struct {
	processIdentity
	number uint64
	name   string
	user   string
}

func (p namespaceProcess) label() string {
	return p.pid + "  " + p.name + "  " + p.user
}

func listNamespaceProcesses(ctx context.Context) ([]namespaceProcess, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	processes := make([]namespaceProcess, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid := entry.Name()
		number, err := strconv.ParseUint(pid, 10, 32)
		if err != nil || !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		identity := namespaceProcessIdentity(pid, info)
		status, _ := os.ReadFile("/proc/" + pid + "/status")
		if err := identity.validate(); err != nil {
			continue
		}
		name, user := parseNamespaceProcessStatus(string(status))
		if name == "" {
			name = "(unavailable)"
		}
		processes = append(processes, namespaceProcess{identity, number, name, user})
	}
	sortNamespaceProcesses(processes)
	return processes, ctx.Err()
}

func parseNamespaceProcessStatus(status string) (name, user string) {
	// proc(3) pads each of these fields to 27 bytes, followed by a space.
	name = strings.TrimSpace(status[:min(27, len(status))])
	user = strings.TrimSpace(status[min(28, len(status)):min(55, len(status))])
	return name, user
}

func sortNamespaceProcesses(processes []namespaceProcess) {
	slices.SortFunc(processes, func(a, b namespaceProcess) int {
		return cmp.Compare(a.number, b.number)
	})
}

func filterNamespaceProcesses(processes []namespaceProcess, query string) []namespaceProcess {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return processes
	}
	matches := make([]namespaceProcess, 0, len(processes))
	for _, process := range processes {
		if strings.Contains(process.pid, query) ||
			strings.Contains(strings.ToLower(process.name), query) ||
			strings.Contains(strings.ToLower(process.user), query) {
			matches = append(matches, process)
		}
	}
	return matches
}

func readNamespaceDescription(ctx context.Context, process processIdentity) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := process.validate(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile("/proc/" + process.pid + "/ns")
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, process.validate()
}
