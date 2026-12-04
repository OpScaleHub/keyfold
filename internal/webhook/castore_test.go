// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func caScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := corev1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestLoadOrCreateCA_SurvivesRestart: a second start (a new pod) gets the
// same CA, so the caBundle already in the webhook config stays valid and
// a freshly signed serving cert verifies against it.
func TestLoadOrCreateCA_SurvivesRestart(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(caScheme(t)).Build()

	crt1, key1, err := LoadOrCreateCA(ctx, c, "keyfold-system", "kf-webhook-ca")
	if err != nil {
		t.Fatal(err)
	}
	crt2, key2, err := LoadOrCreateCA(ctx, c, "keyfold-system", "kf-webhook-ca")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(crt1, crt2) || !bytes.Equal(key1, key2) {
		t.Fatal("second start generated a different CA")
	}

	certs, err := CertsFromCA("kf-webhook", "keyfold-system", crt2, key2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(certs.CertDir) })
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(crt1) {
		t.Fatal("CA PEM not parseable")
	}
	leafPEM, _ := os.ReadFile(filepath.Join(certs.CertDir, "tls.crt"))
	b, _ := pem.Decode(leafPEM)
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "kf-webhook.keyfold-system.svc"}); err != nil {
		t.Fatalf("new pod's serving cert does not verify against the first pod's CA: %v", err)
	}
}

func TestLoadOrCreateCA_RefusesIncompleteSecret(t *testing.T) {
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "ca"}, Data: map[string][]byte{caCertKey: []byte("x")}}
	c := fake.NewClientBuilder().WithScheme(caScheme(t)).WithObjects(s).Build()
	if _, _, err := LoadOrCreateCA(context.Background(), c, "ns", "ca"); err == nil {
		t.Fatal("an incomplete CA Secret was accepted")
	}
}
