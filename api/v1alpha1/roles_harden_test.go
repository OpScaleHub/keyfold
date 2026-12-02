// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"strings"
	"testing"
)

func TestParseRecipientRoles_FailsClosed(t *testing.T) {
	fp := strings.Repeat("AB", 20)
	got := ParseRecipientRoles(map[string]string{RecipientRolesAnnotation: fp + ":Recovery," + fp + ":human"})
	if got[fp] != RoleRecovery {
		t.Fatalf("role = %q, want recovery", got[fp])
	}
}
