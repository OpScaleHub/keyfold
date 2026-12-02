// SPDX-License-Identifier: Apache-2.0

package crypto

import "testing"

// Open and ParseEnvelope read attacker-controlled bytes (anything committed
// to the repository). They must reject garbage with an error, never panic.
func FuzzOpenRejectsGarbage(f *testing.F) {
	key := make([]byte, XChaCha20Poly1305{}.KeySize())
	good, err := SealV2(XChaCha20Poly1305{}, []byte("value"), key, []byte("aad"))
	if err == nil {
		f.Add(good, []byte("aad"))
	}
	f.Add([]byte("RENC"), []byte(""))
	f.Add([]byte("RENC\x02\x00\x00"), []byte("x"))
	f.Fuzz(func(t *testing.T, envelope, aad []byte) {
		_ = ParseEnvelope(envelope)
		_, _ = Open(envelope, key, aad)
	})
}
