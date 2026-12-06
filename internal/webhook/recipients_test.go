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
		return validateWith(context.Background(), c, &Options{Keyring: kr}, obj)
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
	err := validateWith(context.Background(), c, &Options{Keyring: kr}, gitSecret("prod", fpHuman))
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("want a fail-closed error naming the ConfigMap, got %v", err)
	}
}

func keyringEntries(entries ...[3]string) string { // {fpr, role, pub}
	var b strings.Builder
	b.WriteString("recipients:\n")
	for _, e := range entries {
		b.WriteString("  - fingerprint: " + e[0] + "\n    role: " + e[1] + "\n    publicKey: |\n")
		for _, l := range strings.Split(strings.TrimSpace(e[2]), "\n") {
			b.WriteString("      " + l + "\n")
		}
	}
	return b.String()
}

// TestValidate_RolePolicy: namespace role annotations, the cluster default
// for namespaces without them, and denials that name the key's role.
func TestValidate_RolePolicy(t *testing.T) {
	gpgHome(t)
	withStubbedVerify(t, nil)
	ctrl, ctrlPub := genKey(t, "Controller <ctrl@example.test>")
	rec, recPub := genKey(t, "Recovery <rec@example.test>")
	hum, humPub := genKey(t, "Human <hum@example.test>")

	c := fakeClientWithNamespace(t, "tenant", map[string]string{
		RequiredRolesAnnotation: "recovery",
		AllowedRolesAnnotation:  "controller, recovery",
	}).WithObjects(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "plain"}},
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: "keyfold-system", Name: "recipients"},
			Data: map[string]string{RecipientKeyringKey: keyringEntries(
				[3]string{ctrl, "controller", ctrlPub}, [3]string{rec, "recovery", recPub}, [3]string{hum, "human", humPub})},
		}).Build()
	kr := &RecipientKeyring{Reader: c, Namespace: "keyfold-system", Name: "recipients"}

	check := func(o *Options, ns string, to ...string) error {
		blob, err := gpgutil.Encrypt([]byte("k"), to)
		if err != nil {
			t.Fatal(err)
		}
		obj := gitSecret(ns, to...)
		obj.Spec.EncryptedKey = string(blob)
		return validateWith(context.Background(), c, o, obj)
	}
	o := &Options{Keyring: kr}

	if err := check(o, "tenant", ctrl, rec); err != nil {
		t.Fatalf("controller+recovery refused: %v", err)
	}
	err := check(o, "tenant", ctrl)
	if err == nil || !strings.Contains(err.Error(), "role(s) recovery") {
		t.Fatalf("missing recovery role not refused: %v", err)
	}
	err = check(o, "tenant", ctrl, rec, hum)
	if err == nil || !strings.Contains(err.Error(), "(human, Human)") {
		t.Fatalf("want a denial naming the human key's role and name, got %v", err)
	}
	if strings.Contains(err.Error(), "@") {
		t.Fatalf("denial leaks an email address to the tenant: %v", err)
	}

	// A namespace without role annotations: no policy, unless there is a default.
	if err := check(o, "plain", hum); err != nil {
		t.Fatalf("no policy should allow: %v", err)
	}
	def := &Options{Keyring: kr, DefaultRequiredRoles: []string{"recovery"}, DefaultAllowedRoles: []string{"controller", "recovery"}}
	if err := check(def, "plain", hum); err == nil || !strings.Contains(err.Error(), "cluster default") {
		t.Fatalf("cluster default not applied: %v", err)
	}
	if err := check(def, "plain", ctrl, rec); err != nil {
		t.Fatalf("cluster default refused a conforming object: %v", err)
	}

	// Role policy without a keyring fails closed.
	if err := check(nil, "tenant", ctrl, rec); err == nil || !strings.Contains(err.Error(), "recipient keyring") {
		t.Fatalf("role policy without a keyring: %v", err)
	}
}

func TestValidate_RejectsUnknownRoleAnnotation(t *testing.T) {
	withStubbedVerify(t, nil)
	c := fakeClientWithNamespace(t, "prod", map[string]string{AllowedRolesAnnotation: "controller,admin"}).Build()
	if err := validate(context.Background(), c, gitSecret("prod", fpHuman)); err == nil || !strings.Contains(err.Error(), `"admin"`) {
		t.Fatalf("unknown role accepted: %v", err)
	}
}
