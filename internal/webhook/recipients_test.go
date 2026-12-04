// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
)

// genKey creates an unattended key in the current GNUPGHOME and returns
// its fingerprint and armored public key.
func genKey(t *testing.T, uid string) (string, string) {
	t.Helper()
	cmd := exec.Command(gpgutil.Binary, "--batch", "--passphrase", "", "--quick-generate-key", uid, "default", "default", "never")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("generate key: %v: %s", err, stderr.String())
	}
	keys, err := gpgutil.ListPublicKeys(uid)
	if err != nil || len(keys) != 1 {
		t.Fatalf("list key %s: %v %v", uid, keys, err)
	}
	pub, err := gpgutil.ExportPublicKey(keys[0].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	return keys[0].Fingerprint, string(pub)
}

func gpgHome(t *testing.T) {
	t.Helper()
	if !gpgutil.Available() || runtime.GOOS == "windows" {
		t.Skip("gpg not usable here")
	}
	dir, err := os.MkdirTemp("/tmp", "kf-wh-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("gpgconf", "--homedir", dir, "--kill", "all").Run()
		os.RemoveAll(dir)
	})
	t.Setenv("GNUPGHOME", dir)
}

func keyringYAML(fpr, pub string) string {
	var b strings.Builder
	b.WriteString("recipients:\n  - fingerprint: " + fpr + "\n    role: human\n    publicKey: |\n")
	for _, l := range strings.Split(strings.TrimSpace(pub), "\n") {
		b.WriteString("      " + l + "\n")
	}
	return b.String()
}

// TestValidate_RecipientKeyringCatchesSubstitution is threat T11: a blob
// wrapped to an outside key while spec.recipients lists an approved one of
// the same count passes the count check, and must not pass the keyring.
func TestValidate_RecipientKeyringCatchesSubstitution(t *testing.T) {
	gpgHome(t)
	withStubbedVerify(t, nil)
	good, goodPub := genKey(t, "Good <good@example.test>")
	evil, _ := genKey(t, "Evil <evil@example.test>")

	ns := "tenant-a"
	c := fakeClientWithNamespace(t, ns, map[string]string{AllowedRecipientsAnnotation: good}).
		WithObjects(&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: "keyfold-system", Name: "recipients"},
			Data:       map[string]string{RecipientKeyringKey: keyringYAML(good, goodPub)},
		}).Build()
	kr := &RecipientKeyring{Reader: c, Namespace: "keyfold-system", Name: "recipients"}

	seal := func(to string) string {
		blob, err := gpgutil.Encrypt([]byte("k"), []string{to})
		if err != nil {
			t.Fatal(err)
		}
		return string(blob)
	}
	gs := func(blob string, declared ...string) error {
		obj := gitSecret(ns, declared...)
		obj.Spec.EncryptedKey = blob
		return validateWith(context.Background(), c, kr, obj)
	}

	// Honest: wrapped to the approved key, declared as such.
	if err := gs(seal(good), good); err != nil {
		t.Fatalf("honest object refused: %v", err)
	}
	// Substitution: wrapped to the outside key, declaring the approved one.
	// The namespace allow list alone would accept this.
	if err := validate(context.Background(), c, func() *gitsecretv1alpha1.GitSecret {
		o := gitSecret(ns, good)
		o.Spec.EncryptedKey = seal(evil)
		return o
	}()); err != nil {
		t.Fatalf("precondition: without the keyring the substitution passes, got %v", err)
	}
	err := gs(seal(evil), good)
	if err == nil || !strings.Contains(err.Error(), "not in the recipient keyring") {
		t.Fatalf("substitution not caught: %v", err)
	}
	// Declared but not wrapped, and an empty declaration, are refused too.
	if err := gs(seal(good), good, evil); err == nil {
		t.Fatal("declared-but-not-wrapped recipient accepted")
	}
	if err := gs(seal(good)); err == nil || !strings.Contains(err.Error(), "spec.recipients is empty") {
		t.Fatalf("empty spec.recipients accepted: %v", err)
	}
}

func TestValidate_RecipientKeyringMissingConfigMapFailsClosed(t *testing.T) {
	withStubbedVerify(t, nil)
	c := fakeClientWithNamespace(t, "prod", nil).Build()
	kr := &RecipientKeyring{Reader: c, Namespace: "keyfold-system", Name: "absent"}
	err := validateWith(context.Background(), c, kr, gitSecret("prod", fpHuman))
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("want a fail-closed error naming the ConfigMap, got %v", err)
	}
}
