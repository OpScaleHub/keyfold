// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// checkYAML guards every manifest and keyring keyfold parses. It must
// return an error, not panic or hang, on any input.
func FuzzCheckYAML(f *testing.F) {
	f.Add([]byte("a: 1\n"))
	f.Add([]byte("a: &x 1\nb: *x\n"))
	f.Add([]byte("a: 1\na: 2\n"))
	f.Add([]byte("---\na: 1\n---\nb: 2\n"))
	f.Add([]byte("a: [&x [*x, *x], *x]\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		_ = checkYAML(raw)
		var out map[string]any
		_ = strictUnmarshal(raw, &out)
	})
}
