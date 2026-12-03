// SPDX-License-Identifier: Apache-2.0

package gpgutil

import "testing"

func TestCappedBuffer(t *testing.T) {
	b := &cappedBuffer{max: 4}
	if n, err := b.Write([]byte("abcdef")); n != 6 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if !b.overflow || b.String() != "abcd" {
		t.Fatalf("overflow=%v buf=%q", b.overflow, b.String())
	}
}

func TestVerifyPublicKeyBlock_RefusesPrivateArmor(t *testing.T) {
	err := VerifyPublicKeyBlock("0123456789ABCDEF0123456789ABCDEF01234567", []byte("-----BEGIN PGP PRIVATE KEY BLOCK-----\n\n-----END PGP PRIVATE KEY BLOCK-----\n"))
	if err == nil {
		t.Fatal("expected private-key armor to be refused")
	}
}
