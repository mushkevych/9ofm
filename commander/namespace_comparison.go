package commander

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

func namespaceOperations(description namespaceDescription) (operations []namespaceRecord, cwd []string, incomplete bool) {
	for _, record := range description.Records {
		switch {
		case record.Diagnostic != "":
			incomplete = true
			operations = append(operations, record)
		case record.Kind == "cd":
			cwd = append(cwd, record.Target)
		case record.Kind != "":
			operations = append(operations, record)
		}
	}
	return
}

func canonicalNamespaceRecord(record namespaceRecord) namespaceRecord {
	record.Line = 0
	if record.Diagnostic == "" {
		record.Raw = ""
		var flags strings.Builder
		for _, flag := range "abcC" {
			if strings.ContainsRune(record.Flags, flag) {
				flags.WriteRune(flag)
			}
		}
		record.Flags = flags.String()
	}
	return record
}

func namespaceFingerprint(description namespaceDescription) string {
	operations, cwd, _ := namespaceOperations(description)
	if len(operations) == 0 && len(cwd) == 0 {
		return ""
	}
	var key strings.Builder
	key.WriteByte(':')
	for _, record := range operations {
		canonical := canonicalNamespaceRecord(record)
		for _, field := range []string{canonical.Kind, canonical.Flags, canonical.Source, canonical.Target, canonical.Spec, canonical.Raw} {
			key.WriteString(strconv.Itoa(len(field)))
			key.WriteByte(':')
			key.WriteString(field)
		}
	}
	return key.String()
}

func compareNamespaceDescriptions(current, selected namespaceDescription) string {
	before, beforeCWD, beforePartial := namespaceOperations(current)
	after, afterCWD, afterPartial := namespaceOperations(selected)
	var out strings.Builder
	out.WriteString("Recorded namespace comparison\nPaths and effective resolution are unverified.\n")
	if beforePartial || afterPartial {
		out.WriteString("Some records could not be parsed. See Ctrl+T Raw.\n")
	}
	out.WriteString("\nWorking directory\n")
	if slices.Equal(beforeCWD, afterCWD) {
		fmt.Fprintf(&out, "Unchanged: %s\n", displayNamespaceCWD(beforeCWD))
	} else {
		fmt.Fprintf(&out, "Current: %s\nSelected: %s\n", displayNamespaceCWD(beforeCWD), displayNamespaceCWD(afterCWD))
	}
	out.WriteString("\nOperations\n")
	start := out.Len()
	matches, used := matchNamespaceOperations(before, after)

	type destination struct{ kind, path string }
	unmatched := make(map[destination][]int)
	for i, record := range after {
		if !used[i] && record.Diagnostic == "" {
			key := destination{record.Kind, record.Target}
			unmatched[key] = append(unmatched[key], i)
		}
	}
	changed := make([]bool, len(before))
	for i, record := range before {
		if matches[i] >= 0 || record.Diagnostic != "" {
			continue
		}
		key := destination{record.Kind, record.Target}
		if candidates := unmatched[key]; len(candidates) > 0 {
			match := candidates[0]
			unmatched[key] = candidates[1:]
			matches[i], used[match], changed[i] = match, true, true
		}
	}
	moved := reorderedNamespaceOperations(matches)
	for i, record := range before {
		match := matches[i]
		switch {
		case match < 0:
			fmt.Fprintf(&out, "Removed %d: %s\n", record.Line, record.Raw)
		case changed[i]:
			kind := "Changed"
			if moved[i] {
				kind = "Changed and reordered"
			}
			fmt.Fprintf(&out, "%s %d → %d\n  Current: %s\n  Selected: %s\n",
				kind, record.Line, after[match].Line, record.Raw, after[match].Raw)
		case moved[i]:
			fmt.Fprintf(&out, "Reordered %d → %d: %s\n", record.Line, after[match].Line, record.Raw)
		}
	}
	for i, record := range after {
		if !used[i] {
			fmt.Fprintf(&out, "Added %d: %s\n", record.Line, record.Raw)
		}
	}
	if out.Len() == start {
		out.WriteString("No recorded operation changes.\n")
	}
	return out.String()
}

func displayNamespaceCWD(paths []string) string {
	if len(paths) == 0 {
		return "(unrecorded)"
	}
	return strings.Join(paths, " → ")
}

func matchNamespaceOperations(before, after []namespaceRecord) ([]int, []bool) {
	positions := make(map[namespaceRecord][]int)
	for i, record := range after {
		key := canonicalNamespaceRecord(record)
		positions[key] = append(positions[key], i)
	}
	matches := make([]int, len(before))
	used := make([]bool, len(after))
	for i, record := range before {
		key := canonicalNamespaceRecord(record)
		matches[i] = -1
		if candidates := positions[key]; len(candidates) > 0 {
			matches[i] = candidates[0]
			used[candidates[0]] = true
			positions[key] = candidates[1:]
		}
	}
	return matches, used
}

func reorderedNamespaceOperations(matches []int) []bool {
	reordered := make([]bool, len(matches))
	first, last := math.MaxInt, -1
	// An insertion shifts line numbers without reversing the order of any matched pair.
	for i, match := range matches {
		if match >= 0 {
			reordered[i] = match < last
			last = max(last, match)
		}
	}
	for i := len(matches) - 1; i >= 0; i-- {
		if match := matches[i]; match >= 0 {
			reordered[i] = reordered[i] || match > first
			first = min(first, match)
		}
	}
	return reordered
}

func namespaceSimilarityGroups(fingerprints []string) []int {
	counts := make(map[string]int)
	for _, fingerprint := range fingerprints {
		counts[fingerprint]++
	}
	result := make([]int, len(fingerprints))
	groupIDs := make(map[string]int)
	for i, fingerprint := range fingerprints {
		if fingerprint == "" || counts[fingerprint] < 2 {
			continue
		}
		// String keys require exact canonical content equality, including when their hashes collide.
		if groupIDs[fingerprint] == 0 {
			groupIDs[fingerprint] = len(groupIDs) + 1
		}
		result[i] = groupIDs[fingerprint]
	}
	return result
}
