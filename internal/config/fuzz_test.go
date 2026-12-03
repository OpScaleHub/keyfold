// SPDX-License-Identifier: Apache-2.0

package config

import (
	"testing"
	"time"
)

// Patterns come from a committed config, paths from the repository: neither
// may panic the matcher or make it blow up (stacked ** used to be
// exponential before matching was memoised).
func FuzzPatternMatch(f *testing.F) {
	f.Add("secrets/**", "secrets/a/b.yaml")
	f.Add("**/**/**/**/**/*.env", "a/b/c/d/e/f/g/h/i/j/k/l/m/n/o.envx")
	f.Add("secrets/", "secrets/x")
	f.Add("./a/*.yaml", "a/b.yaml")
	f.Add("[", "a")
	f.Fuzz(func(t *testing.T, pattern, path string) {
		if len(pattern) > 256 || len(path) > 512 {
			return
		}
		_ = validatePattern(pattern)
		c := &Config{Patterns: []string{pattern}}
		start := time.Now()
		_, _ = c.Matches(path)
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("Matches(%q, %q) took %v", pattern, path, d)
		}
	})
}
