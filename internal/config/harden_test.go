// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"testing"
)

func TestCanonicalFingerprints(t *testing.T) {
	lo := strings.Repeat("ab", 20)
	got := canonicalFingerprints([]string{strings.ToUpper(lo), lo})
	if len(got) != 1 || got[0] != strings.ToUpper(lo) {
		t.Fatalf("got %v", got)
	}
}

func TestValidate_KeySource(t *testing.T) {
	for _, ks := range []string{"a\nb", "../x", "keys/../../x", "a\x00"} {
		c := defaults(false)
		c.Patterns = []string{"*.env"}
		c.KeySource = ks
		if err := c.Validate(); err == nil {
			t.Errorf("key_source %q accepted", ks)
		}
	}
}

func TestMatchGlob_Hardening(t *testing.T) {
	for _, c := range []struct {
		pat, path string
		want      bool
	}{
		{"secrets/", "secrets/a/b.env", true},
		{"./secrets/*.env", "secrets/a.env", true},
		{"/secrets/**", "secrets/x", true},
		{"**/**/**/**/**/**/**/**/**/**/x", strings.Repeat("a/", 40) + "y", false},
	} {
		got, err := matchGlob(c.pat, c.path)
		if err != nil || got != c.want {
			t.Errorf("matchGlob(%q,%q) = %v,%v want %v", c.pat, c.path, got, err, c.want)
		}
	}
	for _, bad := range []string{"!secret.env", "a\\b", "a/../b", "a//b"} {
		if validatePattern(bad) == nil {
			t.Errorf("pattern %q accepted", bad)
		}
	}
}
