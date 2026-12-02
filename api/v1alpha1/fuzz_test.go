// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "testing"

// The recipient-roles annotation is user-supplied object metadata.
func FuzzParseRecipientRoles(f *testing.F) {
	f.Add("ABCDEF0123456789ABCDEF0123456789ABCDEF01:recovery")
	f.Add(",,:,::")
	f.Fuzz(func(t *testing.T, raw string) {
		_ = ParseRecipientRoles(map[string]string{RecipientRolesAnnotation: raw})
	})
}
