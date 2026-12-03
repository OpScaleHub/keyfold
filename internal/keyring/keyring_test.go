// SPDX-License-Identifier: Apache-2.0

package keyring

import (
	"strings"
	"testing"
)

const (
	fpA = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	fpB = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	fpC = "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
	fpD = "DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
)

func TestParseAndSelect(t *testing.T) {
	raw := "recipients:\n" +
		"  - fingerprint: " + strings.ToLower(fpA) + "\n" + // no role: human
		"  - fingerprint: " + fpB + "\n    role: recovery\n" +
		"  - fingerprint: " + fpC + "\n    role: controller\n" +
		"  - fingerprint: " + fpD + "\n    role: deprecated\n" +
		"  - fingerprint: " + fpA + "\n    role: controller\n" // duplicate: first wins
	e, err := Parse("k", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 4 || e[0].Fingerprint != fpA || e[0].Role != RoleHuman {
		t.Fatalf("entries: %+v", e)
	}
	got, err := Select(e, nil)
	if err != nil || strings.Join(got, ",") != fpA+","+fpB {
		t.Fatalf("default roles: %v %v", got, err)
	}
	got, err = Select(e, []string{RoleController})
	if err != nil || strings.Join(got, ",") != fpC {
		t.Fatalf("controller: %v %v", got, err)
	}
	if _, err := Select(e, []string{RoleDeprecated}); err == nil {
		t.Fatal("deprecated selectable")
	}
	if _, err := Select(e[2:3], nil); err == nil {
		t.Fatal("empty selection accepted")
	}
}

func TestParseRejects(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":       "recipients: []\n",
		"short fpr":   "recipients:\n  - fingerprint: ABCD\n",
		"bad role":    "recipients:\n  - fingerprint: " + fpA + "\n    role: admin\n",
	} {
		if _, err := Parse("k", []byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Extra fields are tolerated, matching the keyfold CLI's reader.
func TestParseToleratesExtraFields(t *testing.T) {
	if _, err := Parse("k", []byte("recipients:\n  - fingerprint: "+fpA+"\n    name: Ops\n")); err != nil {
		t.Fatal(err)
	}
}
