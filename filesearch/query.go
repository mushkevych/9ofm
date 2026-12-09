// Package filesearch searches directory entry names in one filesystem context.
package filesearch

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

type MatchMode uint8

const (
	MatchGlob MatchMode = iota
	MatchLiteral
	MatchRegex
)

type Query struct {
	Root               string
	Pattern            string
	Mode               MatchMode
	Recursive          bool
	CaseSensitive      bool
	IncludeFiles       bool
	IncludeDirectories bool
	IncludeHidden      bool
	IncludeSystemTrees bool
}

func (q Query) prepare() (string, func(string) bool, error) {
	if !path.IsAbs(q.Root) {
		return "", nil, fmt.Errorf("search root must be an absolute namespace path")
	}
	root := path.Clean(q.Root)
	if !fs.ValidPath(relativePath(root)) || strings.ContainsRune(q.Root, 0) {
		return "", nil, fmt.Errorf("invalid search root %q", q.Root)
	}
	if !q.IncludeFiles && !q.IncludeDirectories {
		return "", nil, fmt.Errorf("include files, directories, or both")
	}
	if q.Pattern == "" {
		return "", nil, fmt.Errorf("enter a search pattern")
	}
	match, err := q.matcher()
	return root, match, err
}

func (q Query) matcher() (func(string) bool, error) {
	pattern := q.Pattern
	if q.Mode == MatchRegex {
		// Use Go's Unicode case folding. Inline regex flags retain their
		// standard behavior and may override the query's default.
		if !q.CaseSensitive {
			pattern = "(?i)" + pattern
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid regular expression: %w", err)
		}
		return re.MatchString, nil
	}

	// Literal and glob matching lowercase both operands using Go's Unicode
	// lowercase mapping. Glob bracket classes and ranges use the mapped runes.
	normalize := func(name string) string {
		if q.CaseSensitive {
			return name
		}
		return strings.ToLower(name)
	}
	pattern = normalize(pattern)
	switch q.Mode {
	case MatchGlob:
		if _, err := path.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", q.Pattern, err)
		}
		return func(name string) bool {
			matched, _ := path.Match(pattern, normalize(name))
			return matched
		}, nil
	case MatchLiteral:
		return func(name string) bool {
			return strings.Contains(normalize(name), pattern)
		}, nil
	default:
		return nil, fmt.Errorf("unknown match mode %d", q.Mode)
	}
}

func relativePath(absolute string) string {
	if absolute == "/" {
		return "."
	}
	return strings.TrimPrefix(absolute, "/")
}

// Matches applies the path and entry filters to a known result.
func (q Query) Matches(result Result, namespace Namespace) bool {
	root, match, err := q.prepare()
	if err != nil || (!q.IncludeSystemTrees && namespace.excludes(result.FullPath)) {
		return false
	}
	relative, within := strings.CutPrefix(result.FullPath, strings.TrimSuffix(root, "/")+"/")
	if !within || relative == "" || (!q.Recursive && strings.Contains(relative, "/")) {
		return false
	}
	if !q.IncludeHidden {
		for component := range strings.SplitSeq(relative, "/") {
			if strings.HasPrefix(component, ".") {
				return false
			}
		}
	}
	if result.Info.IsDir() {
		return q.IncludeDirectories && match(path.Base(relative))
	}
	return q.IncludeFiles && match(path.Base(relative))
}
