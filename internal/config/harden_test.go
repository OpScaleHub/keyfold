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
