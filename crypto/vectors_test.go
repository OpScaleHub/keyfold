// SPDX-License-Identifier: Apache-2.0

package crypto

import (
	"bytes"
	stdaes "crypto/aes"
	stdcipher "crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
)

// Conformance vectors for the envelope format (docs/reference/format.md).
// Third-party sealers (browser, other languages) test against
// spec/vectors/envelope-v1.json; this test keeps keyfold itself honest:
// every vector must open with Open, and must be reproduced byte for byte
// from its inputs. Regenerate only for a deliberate, documented format
// addition: go test ./crypto -run TestEnvelopeVectors -update-vectors

var updateVectors = flag.Bool("update-vectors", false, "rewrite spec/vectors/envelope-v1.json")

const vectorsPath = "../spec/vectors/envelope-v1.json"

type vectorFile struct {
	Comment string   `json:"comment"`
	Vectors []vector `json:"vectors"`
	Invalid []bad    `json:"invalid"`
}

type vector struct {
	Name      string `json:"name"`
	Cipher    string `json:"cipher"`
	Version   int    `json:"version"`
	KeyHex    string `json:"key_hex"`
	NonceHex  string `json:"nonce_hex"`
	AAD       string `json:"aad"`
	Plaintext string `json:"plaintext"`
	Envelope  string `json:"envelope_b64"`
}

type bad struct {
	Name     string `json:"name"`
	KeyHex   string `json:"key_hex"`
	AAD      string `json:"aad"`
	Envelope string `json:"envelope_b64"`
	Why      string `json:"why"`
}

// build is an independent implementation of the documented layout, so the
// vectors don't simply mirror seal()'s own code.
func build(t *testing.T, cipherName string, version int, key, nonce []byte, aad, plaintext string) []byte {
	t.Helper()
	header := append([]byte("RENC"), byte(version), byte(len(cipherName)))
	header = append(header, cipherName...)
	ad := []byte(aad)
	if version == 2 {
		ad = append(append([]byte{}, header...), ad...)
	}
	var aead stdcipher.AEAD
	var err error
	switch cipherName {
	case "xchacha20poly1305":
		aead, err = chacha20poly1305.NewX(key)
	case "aes256gcm":
		var b stdcipher.Block
		if b, err = stdaes.NewCipher(key); err == nil {
			aead, err = stdcipher.NewGCM(b)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(nonce) != aead.NonceSize() {
		t.Fatalf("%s needs a %d-byte nonce", cipherName, aead.NonceSize())
	}
	out := append(header, nonce...)
	return aead.Seal(out, nonce, []byte(plaintext), ad)
}

func seq(n int, start byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func generate(t *testing.T) vectorFile {
	key := seq(32, 0x00)
	key2 := seq(32, 0x80)
	n24, n12 := seq(24, 0x40), seq(12, 0x60)
	mk := func(name, c string, v int, k, n []byte, aad, pt string) vector {
		return vector{name, c, v, hex.EncodeToString(k), hex.EncodeToString(n), aad, pt,
			base64.StdEncoding.EncodeToString(build(t, c, v, k, n, aad, pt))}
	}
	vs := []vector{
		mk("gitsecret value (v1, xchacha20poly1305)", "xchacha20poly1305", 1, key, n24, "team-demo-prod/shop-config/DB_PASSWORD", "hunter2"),
		mk("empty value", "xchacha20poly1305", 1, key, n24, "ns/name/EMPTY", ""),
		mk("utf-8 and newlines", "xchacha20poly1305", 1, key2, n24, "default/app/config.yaml", "naïve: ✓\nline2\n"),
		mk("aes256gcm (v1)", "aes256gcm", 1, key, n12, "ns/name/K", "value"),
		mk("whole-file envelope (v2, header authenticated)", "xchacha20poly1305", 2, key, n24, "secrets/db.yaml", "password: hunter2\n"),
	}
	first, _ := base64.StdEncoding.DecodeString(vs[0].Envelope)
	tampered := append([]byte{}, first...)
	tampered[len(tampered)-1] ^= 0x01
	v2, _ := base64.StdEncoding.DecodeString(vs[4].Envelope)
	v2hdr := append([]byte{}, v2...)
	v2hdr[4] = 1 // claim v1: the header was authenticated under v2
	return vectorFile{
		Comment: "keyfold envelope conformance vectors; see docs/reference/format.md. A conforming sealer reproduces envelope_b64 exactly from the inputs (with the given nonce), and a conforming opener returns plaintext for every vector and fails for every entry in invalid.",
		Vectors: vs,
		Invalid: []bad{
			{"value moved to another object", vs[0].KeyHex, "team-demo-prod/other-config/DB_PASSWORD", vs[0].Envelope, "AAD binds namespace/name/key"},
			{"value moved to another namespace", vs[0].KeyHex, "team-demo-dev/shop-config/DB_PASSWORD", vs[0].Envelope, "AAD binds namespace/name/key"},
			{"wrong key", vs[2].KeyHex, vs[0].AAD, vs[0].Envelope, "content key differs"},
			{"tampered ciphertext", vs[0].KeyHex, vs[0].AAD, base64.StdEncoding.EncodeToString(tampered), "AEAD tag"},
			{"v2 header rewritten to v1", vs[4].KeyHex, vs[4].AAD, base64.StdEncoding.EncodeToString(v2hdr), "v2 authenticates its header"},
		},
	}
}

func TestEnvelopeVectors(t *testing.T) {
	if *updateVectors {
		b, _ := json.MarshalIndent(generate(t), "", "  ")
		if err := os.WriteFile(vectorsPath, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var f vectorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) == 0 || len(f.Invalid) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range f.Vectors {
		key, _ := hex.DecodeString(v.KeyHex)
		nonce, _ := hex.DecodeString(v.NonceHex)
		env, _ := base64.StdEncoding.DecodeString(v.Envelope)
		if got := build(t, v.Cipher, v.Version, key, nonce, v.AAD, v.Plaintext); !bytes.Equal(got, env) {
			t.Errorf("%s: envelope not reproducible from its inputs", v.Name)
		}
		pt, err := Open(env, key, []byte(v.AAD))
		if err != nil || string(pt) != v.Plaintext {
			t.Errorf("%s: Open = %q, %v", v.Name, pt, err)
		}
		// keyfold's own Seal must produce the same layout (random nonce).
		var sealed []byte
		c, _ := ByName(v.Cipher)
		if v.Version == 2 {
			sealed, err = SealV2(c, []byte(v.Plaintext), key, []byte(v.AAD))
		} else {
			sealed, err = Seal(c, []byte(v.Plaintext), key, []byte(v.AAD))
		}
		hdr := 4 + 2 + len(v.Cipher)
		if err != nil || !bytes.Equal(sealed[:hdr], env[:hdr]) || len(sealed) != len(env) {
			t.Errorf("%s: Seal's header or length differs from the vector", v.Name)
		}
	}
	for _, b := range f.Invalid {
		key, _ := hex.DecodeString(b.KeyHex)
		env, _ := base64.StdEncoding.DecodeString(b.Envelope)
		if _, err := Open(env, key, []byte(b.AAD)); err == nil {
			t.Errorf("invalid vector %q opened (%s)", b.Name, b.Why)
		}
	}
}
