package commander

import (
	"fmt"
	"strings"
)

type namespaceDescription struct {
	Raw     string
	Records []namespaceRecord
}

type namespaceRecord struct {
	Line       int
	Raw        string
	Kind       string
	Flags      string
	Source     string
	Target     string
	Spec       string
	Channel    string
	Diagnostic string
}

func parseNamespaceDescription(raw string) namespaceDescription {
	description := namespaceDescription{Raw: raw}
	if raw == "" {
		return description
	}
	for i, line := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		description.Records = append(description.Records, parseNamespaceRecord(i+1, line))
	}
	return description
}

func parseNamespaceRecord(number int, line string) namespaceRecord {
	record := namespaceRecord{Line: number, Raw: line}
	words, err := namespaceWords(line)
	if err != nil {
		record.Diagnostic = err.Error()
		return record
	}
	if len(words) == 0 {
		return record
	}
	record.Kind = words[0].text
	args := words[1:]
	switch record.Kind {
	case "cd":
		if len(args) != 1 || args[0].text == "" {
			record.Diagnostic = "cd requires a working directory"
			break
		}
		record.Target = args[0].text
	case "bind", "mount":
		for len(args) > 0 && !args[0].quoted && strings.HasPrefix(args[0].text, "-") {
			record.Flags += strings.TrimPrefix(args[0].text, "-")
			if args[0].text == "-" {
				record.Diagnostic = "empty flag group"
				return record
			}
			args = args[1:]
		}
		switch {
		case strings.ContainsFunc(record.Flags, func(flag rune) bool { return !strings.ContainsRune("abcC", flag) }):
			record.Diagnostic = "unknown mount or bind flags"
		case strings.Contains(record.Flags, "a") && strings.Contains(record.Flags, "b"):
			record.Diagnostic = "before and after flags conflict"
		case record.Kind == "bind" && strings.Contains(record.Flags, "C"):
			record.Diagnostic = "cache flag requires a mount"
		case len(args) < 2 || len(args) > 3 || (record.Kind == "bind" && len(args) != 2):
			record.Diagnostic = "invalid number of operands"
		case args[0].text == "" || args[1].text == "":
			record.Diagnostic = "source and target paths are required"
		default:
			record.Source, record.Target = args[0].text, args[1].text
			if len(args) == 3 {
				record.Spec = args[2].text
			}
			if record.Kind == "mount" {
				record.Channel = describeNamespaceChannel(record.Source)
			}
		}
	default:
		record.Diagnostic = "unrecognized record"
	}
	return record
}

func describeNamespaceChannel(source string) string {
	switch {
	case strings.HasPrefix(source, "/srv/"), strings.HasPrefix(source, "#s/"):
		return "named service path"
	case strings.HasPrefix(source, "#|/"):
		return "unnamed pipe channel"
	default:
		// The namespace text does not say whether the kernel printed a service name or the channel path.
		return "channel type unknown"
	}
}

type namespaceWord struct {
	text   string
	quoted bool
}

func namespaceWords(line string) ([]namespaceWord, error) {
	const separators = " \t\r"
	var words []namespaceWord
	for line = strings.TrimLeft(line, separators); line != ""; line = strings.TrimLeft(line, separators) {
		var word strings.Builder
		var quoted, inQuote bool
		i := 0
		for i < len(line) && (inQuote || !strings.ContainsRune(separators, rune(line[i]))) {
			if line[i] != '\'' {
				word.WriteByte(line[i])
				i++
				continue
			}
			quoted = true
			if inQuote && i+1 < len(line) && line[i+1] == '\'' {
				word.WriteByte('\'')
				i += 2
				continue
			}
			inQuote = !inQuote
			i++
		}
		if inQuote {
			return nil, fmt.Errorf("unterminated Plan 9 quote")
		}
		words = append(words, namespaceWord{word.String(), quoted})
		line = line[i:]
	}
	return words, nil
}

func (description namespaceDescription) topology() string {
	var result strings.Builder
	result.WriteString("Recorded namespace operations\nPath access and resolution are unverified.\n")
	start := result.Len()
	for _, record := range description.Records {
		switch {
		case record.Diagnostic != "":
			fmt.Fprintf(&result, "\n%d  %s\n    %s\n", record.Line, record.Diagnostic, record.Raw)
		case record.Kind == "cd":
			fmt.Fprintf(&result, "\n%d  Working directory\n    %s\n", record.Line, record.Target)
		case record.Kind != "":
			position := "replace"
			switch {
			case strings.Contains(record.Flags, "b"):
				position = "before"
			case strings.Contains(record.Flags, "a"):
				position = "after"
			}
			fmt.Fprintf(&result, "\n%d  %s · %s", record.Line, record.Kind, position)
			if record.Flags != "" {
				fmt.Fprintf(&result, " (-%s)", record.Flags)
			}
			fmt.Fprintf(&result, "\n    To %s\n    From %s\n", record.Target, record.Source)
			if record.Channel != "" {
				fmt.Fprintf(&result, "    %s\n", record.Channel)
			}
			if record.Spec != "" {
				fmt.Fprintf(&result, "    Tree %s\n", record.Spec)
			}
		}
	}
	if result.Len() == start {
		result.WriteString("\nNo namespace records.\n")
	}
	return result.String()
}
