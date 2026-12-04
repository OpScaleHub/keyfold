// SPDX-License-Identifier: Apache-2.0

// Package keyring reads a keyring file (docs/architecture/keyring.md) for
// the git plugin: the same file GitSecrets are sealed from, so both draw
// their recipients from one source (ADR-0008).
package keyring

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"gopkg.in/yaml.v3"
)

// Roles, as in api/v1alpha1 (kept as strings so git-keyfold does not
// depend on the Kubernetes API packages).
const (
	RoleHuman      = "human"
	RoleController = "controller"
	RoleRecovery   = "recovery"
	RoleDeprecated = "deprecated"
)

// DefaultRoles wrap the repository key when a config selects none: the
// people who seal, and the offline recovery key. Not the controller: no
// cluster needs the repository's sealing inputs.
var DefaultRoles = []string{RoleHuman, RoleRecovery}

const maxBytes = 1 << 20

// Entry is one keyring recipient.
type Entry struct {
	Fingerprint string `yaml:"fingerprint"`
	Role        string `yaml:"role,omitempty"`
	PublicKey   string `yaml:"publicKey,omitempty"`
}

type file struct {
	Recipients []Entry `yaml:"recipients"`
}

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool {
	switch r {
	case RoleHuman, RoleController, RoleRecovery, RoleDeprecated:
		return true
	}
	return false
}

// Load reads and validates a local keyring file. Fingerprints are
// upper-cased, an empty role means human, and duplicates are dropped.
func Load(path string) ([]Entry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("keyring %s: %w", path, err)
	}
	return Parse(path, raw)
}

// Parse is Load for bytes already read; name is used in errors.
func Parse(name string, raw []byte) ([]Entry, error) {
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("keyring %s: %d bytes, over the %d limit", name, len(raw), maxBytes)
	}
	var f file
	// Unknown fields are tolerated, as the keyfold CLI does, since both
	// read the same file (a keyring may carry notes such as a name).
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("keyring %s: %w", name, err)
	}
	if len(f.Recipients) == 0 {
		return nil, fmt.Errorf("keyring %s lists no recipients", name)
	}
	var out []Entry
	seen := map[string]bool{}
	for i, e := range f.Recipients {
		if !gpgutil.ValidFingerprint(e.Fingerprint) {
			return nil, fmt.Errorf("keyring %s: recipients[%d].fingerprint %q is not a full GPG fingerprint", name, i, e.Fingerprint)
		}
		e.Fingerprint = strings.ToUpper(e.Fingerprint)
		if e.Role == "" {
			e.Role = RoleHuman
		}
		if !ValidRole(e.Role) {
			return nil, fmt.Errorf("keyring %s: recipients[%d].role %q is not valid (human|controller|recovery|deprecated)", name, i, e.Role)
		}
		if seen[e.Fingerprint] {
			continue
		}
		seen[e.Fingerprint] = true
		out = append(out, e)
	}
	return out, nil
}

// Select returns the fingerprints of entries whose role is in roles (or
// DefaultRoles when roles is empty), in keyring order. Deprecated entries
// are never selected. Selecting nothing is an error: a key wrapped to
// nobody is a key nobody can open.
func Select(entries []Entry, roles []string) ([]string, error) {
	if len(roles) == 0 {
		roles = DefaultRoles
	}
	want := map[string]bool{}
	for _, r := range roles {
		if r == RoleDeprecated {
			return nil, fmt.Errorf("keyring: role %q cannot be selected", r)
		}
		if !ValidRole(r) {
			return nil, fmt.Errorf("keyring: unknown role %q", r)
		}
		want[r] = true
	}
	var fps []string
	for _, e := range entries {
		if want[e.Role] {
			fps = append(fps, e.Fingerprint)
		}
	}
	if len(fps) == 0 {
		return nil, fmt.Errorf("keyring: no recipient has role %s", strings.Join(roles, " or "))
	}
	return fps, nil
}

// UsePublicKeys makes the selected entries' embedded publicKey blocks
// usable for encryption in this process, each verified to be exactly the
// key its fingerprint names, without importing them into the user's own
// GPG keyring. Entries without publicKey must already be in that keyring.
// The returned cleanup must be called.
func UsePublicKeys(entries []Entry, selected []string) (func(), error) {
	sel := map[string]bool{}
	for _, f := range selected {
		sel[f] = true
	}
	var scratch *gpgutil.ScratchPublicKeyring
	for _, e := range entries {
		if !sel[e.Fingerprint] || strings.TrimSpace(e.PublicKey) == "" {
			continue
		}
		if scratch == nil {
			var err error
			if scratch, err = gpgutil.NewScratchPublicKeyring(); err != nil {
				return nil, err
			}
		}
		if err := scratch.ImportFor(e.Fingerprint, []byte(e.PublicKey)); err != nil {
			scratch.Close()
			return nil, fmt.Errorf("keyring: %w", err)
		}
	}
	if scratch == nil {
		return func() {}, nil
	}
	prev := gpgutil.ExtraPublicKeyrings
	gpgutil.ExtraPublicKeyrings = append(append([]string(nil), prev...), scratch.Keybox())
	return func() {
		gpgutil.ExtraPublicKeyrings = prev
		scratch.Close()
	}, nil
}

// Index resolves the key IDs in a wrapped blob to keyring entries.
type Index struct {
	ByKeyID map[string]string // key ID (primary or subkey) -> fingerprint
	Role    map[string]string // fingerprint -> role
	UID     map[string]string // fingerprint -> first user ID of its public key
}

// Describe names a fingerprint for messages: "ABCD…12345678 (recovery,
// Ops Recovery)", with the user ID's name only (no email), or the bare
// fingerprint if unknown.
func (x *Index) Describe(fpr string) string {
	fpr = strings.ToUpper(fpr)
	role, ok := x.Role[fpr]
	if !ok {
		return fpr
	}
	if name := uidName(x.UID[fpr]); name != "" {
		return fmt.Sprintf("%s (%s, %s)", fpr, role, name)
	}
	return fmt.Sprintf("%s (%s)", fpr, role)
}

// uidName is a user ID without its email address and comment: denial
// messages reach every tenant on a shared cluster, and the platform's
// staff emails should not.
func uidName(uid string) string {
	if i := strings.IndexAny(uid, "<("); i >= 0 {
		uid = uid[:i]
	}
	return strings.TrimSpace(uid)
}

// KeyIDIndex builds an Index from entries, using each entry's embedded
// publicKey (verified to be exactly that key). Every entry must carry a
// publicKey: the index is what proves which keys a wrapped blob is really
// encrypted to. Two entries sharing a key ID are refused, since the
// mapping would be ambiguous.
func KeyIDIndex(entries []Entry) (*Index, error) {
	scratch, err := gpgutil.NewScratchPublicKeyring()
	if err != nil {
		return nil, err
	}
	defer scratch.Close()
	x := &Index{ByKeyID: map[string]string{}, Role: map[string]string{}, UID: map[string]string{}}
	for _, e := range entries {
		if strings.TrimSpace(e.PublicKey) == "" {
			return nil, fmt.Errorf("keyring: %s has no publicKey; every entry needs one to verify recipients", e.Fingerprint)
		}
		if err := scratch.ImportFor(e.Fingerprint, []byte(e.PublicKey)); err != nil {
			return nil, fmt.Errorf("keyring: %w", err)
		}
		x.Role[e.Fingerprint] = e.Role
	}
	byFpr, err := scratch.KeyIDs()
	if err != nil {
		return nil, err
	}
	for fpr, info := range byFpr {
		x.UID[fpr] = info.UID
		for _, id := range info.IDs {
			if other, dup := x.ByKeyID[id]; dup && other != fpr {
				return nil, fmt.Errorf("keyring: key ID %s belongs to both %s and %s", id, other, fpr)
			}
			x.ByKeyID[id] = fpr
		}
	}
	return x, nil
}
