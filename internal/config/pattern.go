// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Matches reports whether relPath (repo-relative, either slash style) is
// selected for encryption: it must match at least one entry in Patterns
// and none in Exclude.
func (c *Config) Matches(relPath string) (bool, error) {
	relPath = filepath.ToSlash(relPath)

	matched := false
	for _, p := range c.Patterns {
		ok, err := matchGlob(p, relPath)
		if err != nil {
			return false, fmt.Errorf("config: pattern %q: %w", p, err)
		}
		if ok {
			matched = true
			break
		}
	}
	if !matched {
		return false, nil
	}

	for _, e := range c.Exclude {
		ok, err := matchGlob(e, relPath)
		if err != nil {
			return false, fmt.Errorf("config: exclude %q: %w", e, err)
		}
		if ok {
			return false, nil
		}
	}
	return true, nil
}

// matchGlob matches a gitignore-style glob against a slash-separated path.
// A "**" path segment matches zero or more whole segments; other segments
// are matched with filepath.Match (supporting *, ?, and [...] within a
// single segment).
//
// A leading "/" is stripped first: patterns are always repo-root-relative
// (there's no other base they could match against), so "/secrets/**" and
// "secrets/**" are the same pattern. Without this, splitting "/secrets/**"
// on "/" produces a leading empty segment that can never match a real path
// segment, silently failing every match — a natural typo that otherwise
// makes a pattern validate cleanly while matching nothing (hooks/verify
// fail open with no error).
func matchGlob(pattern, path string) (bool, error) {
	pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "./"), "/")
	// gitignore semantics: a trailing "/" names a directory, i.e.
	// everything under it. Without this, "secrets/" matched nothing.
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	// Collapse runs of "**": they mean the same as one, and each extra one
	// multiplies the matcher's work.
	var pat []string
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" && len(pat) > 0 && pat[len(pat)-1] == "**" {
			continue
		}
		pat = append(pat, seg)
	}
	m := &segMatcher{pat: pat, path: strings.Split(path, "/"), memo: map[[2]int]int8{}}
	return m.match(0, 0)
}

// segMatcher matches pattern segments against path segments, memoising
// (pattern index, path index) so stacked "**" segments stay polynomial
// instead of exponential.
type segMatcher struct {
	pat, path []string
	memo      map[[2]int]int8 // 1 = match, -1 = no match
}

func (m *segMatcher) match(i, j int) (bool, error) {
	if v, ok := m.memo[[2]int{i, j}]; ok {
		return v == 1, nil
	}
	ok, err := m.matchUncached(i, j)
	if err != nil {
		return false, err
	}
	if ok {
		m.memo[[2]int{i, j}] = 1
	} else {
		m.memo[[2]int{i, j}] = -1
	}
	return ok, nil
}

func (m *segMatcher) matchUncached(i, j int) (bool, error) {
	if i == len(m.pat) {
		return j == len(m.path), nil
	}
	if m.pat[i] == "**" {
		if i == len(m.pat)-1 {
			return true, nil
		}
		for k := j; k <= len(m.path); k++ {
			ok, err := m.match(i+1, k)
			if err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	if j == len(m.path) {
		return false, nil
	}
	ok, err := filepath.Match(m.pat[i], m.path[j])
	if err != nil || !ok {
		return false, err
	}
	return m.match(i+1, j+1)
}

// validatePattern rejects pattern forms that would validate cleanly but
// silently match nothing (so hooks and verify would fail open).
func validatePattern(p string) error {
	switch {
	case strings.TrimSpace(p) == "":
		return fmt.Errorf("empty pattern")
	case strings.HasPrefix(p, "!"):
		return fmt.Errorf("negation ('!') is not supported; use 'exclude' instead")
	case strings.Contains(p, "\\"):
		return fmt.Errorf("use '/' as the path separator, not '\\'")
	}
	for _, seg := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(p, "./"), "/"), "/"), "/") {
		if seg == "." || seg == ".." {
			return fmt.Errorf("'.' and '..' segments never match; write the path relative to the repository root")
		}
		if seg == "" {
			return fmt.Errorf("empty path segment ('//')")
		}
	}
	if _, err := filepath.Match(lastSegment(p), "x"); err != nil {
		return err
	}
	return nil
}

// lastSegment is used by Validate to sanity-check pattern syntax without
// needing a real path to match against.
func lastSegment(pattern string) string {
	segs := strings.Split(pattern, "/")
	return segs[len(segs)-1]
}
