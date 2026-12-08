package commander

import (
	"context"
	"fmt"
	"os"
)

func readNamespaceViews(ctx context.Context, selected processIdentity, compare bool) ([namespaceViewCount]string, error) {
	var views [namespaceViewCount]string
	data, err := readNamespaceDescription(ctx, selected)
	if err != nil {
		return views, err
	}
	description := parseNamespaceDescription(string(data))
	if !compare {
		views[namespaceTopologyView] = description.topology()
		views[namespaceRawView] = description.Raw
		return views, nil
	}

	pid := fmt.Sprint(os.Getpid())
	info, err := os.Stat("/proc/" + pid)
	if err != nil {
		return views, fmt.Errorf("current namespace: %w", err)
	}
	current := description
	if namespaceProcessIdentity(pid, info) != selected {
		raw, err := readNamespaceDescription(ctx, namespaceProcessIdentity(pid, info))
		if err != nil {
			return views, fmt.Errorf("current namespace: %w", err)
		}
		current = parseNamespaceDescription(string(raw))
	}
	views[namespaceTopologyView] = fmt.Sprintf("Current 9ofm PID %s → selected PID %s\n%s",
		pid, selected.pid, compareNamespaceDescriptions(current, description))
	views[namespaceRawView] = fmt.Sprintf("Current 9ofm namespace (PID %s)\n%s\n\nSelected namespace (PID %s)\n%s",
		pid, current.Raw, selected.pid, description.Raw)
	return views, nil
}

func (p *namespacePicker) toggleGroups() {
	p.grouping = !p.grouping
	p.groupToggle.SetLabel("Ctrl+G Group")
	if p.grouping {
		p.groupToggle.SetLabel("Ctrl+G Ungroup")
	}
	p.refreshGroups()
}

func (p *namespacePicker) refreshGroups() {
	if p.cancelGroups != nil {
		p.cancelGroups()
	}
	p.groups = nil
	p.groupScan = p.grouping && !p.scanning
	p.updateProcessList(p.filter.GetText())
	if !p.groupScan {
		return
	}

	ctx, cancel := context.WithCancel(p.ctx)
	p.cancelGroups = cancel
	processes := p.processes
	go func() {
		fingerprints := make([]string, len(processes))
		for i, process := range processes {
			if ctx.Err() != nil {
				return
			}
			data, err := readNamespaceDescription(ctx, process.processIdentity)
			if err == nil {
				fingerprints[i] = namespaceFingerprint(parseNamespaceDescription(string(data)))
			}
		}
		ids := namespaceSimilarityGroups(fingerprints)
		groups := make(map[processIdentity]int)
		for i, group := range ids {
			if group != 0 {
				groups[processes[i].processIdentity] = group
			}
		}
		p.update(ctx, func() {
			p.groupScan = false
			p.groups = groups
			p.updateProcessList(p.filter.GetText())
		})
	}()
}
