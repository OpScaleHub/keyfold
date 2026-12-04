// SPDX-License-Identifier: Apache-2.0

// Package webhook provides the validating admission webhook for GitSecret
// objects: it promotes sealer.VerifyRecipients from a reconcile-time
// warning to an admission-time rejection, and optionally enforces a
// per-namespace required-recipient set. It deliberately manages its own
// self-signed serving certificate so the controller has no cert-manager
// dependency.
package webhook

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// Certs holds the PEM bytes the webhook server and the
// ValidatingWebhookConfiguration need.
type Certs struct {
	CAPEM   []byte
	CertDir string // directory holding tls.crt / tls.key for the webhook server
}

// GenerateCerts creates a CA and a leaf serving certificate valid for
// <service>.<namespace>.svc (and .svc.cluster.local), writes tls.crt /
// tls.key into a fresh temp dir, and returns the CA PEM (for injecting
// into the ValidatingWebhookConfiguration) and that dir.
func GenerateCerts(service, namespace string) (*Certs, error) {
	caPEM, caKeyPEM, err := NewCA()
	if err != nil {
		return nil, err
	}
	return CertsFromCA(service, namespace, caPEM, caKeyPEM)
}

// NewCA creates a self-signed CA and returns its certificate and key, PEM.
func NewCA() (certPEM, keyPEM []byte, err error) {
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("webhook: generate CA key: %w", err)
	}
	now := time.Now()
	caTmpl := &x509.Certificate{
		SerialNumber:          bigSerial(),
		Subject:               pkix.Name{CommonName: "keyfold-controller-webhook-ca"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, nil, fmt.Errorf("webhook: self-sign CA: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(caKey)}), nil
}

// CertsFromCA signs a fresh serving certificate with the given CA (PEM)
// and writes it as GenerateCerts does. Keeping the CA across restarts
// keeps the ValidatingWebhookConfiguration's caBundle valid for every new
// pod, so a restart has no window in which admission fails TLS.
func CertsFromCA(service, namespace string, caPEM, caKeyPEM []byte) (*Certs, error) {
	cb, _ := pem.Decode(caPEM)
	kb, _ := pem.Decode(caKeyPEM)
	if cb == nil || kb == nil {
		return nil, fmt.Errorf("webhook: CA certificate or key is not PEM")
	}
	caCert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("webhook: parse CA: %w", err)
	}
	caKey, err := x509.ParsePKCS1PrivateKey(kb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("webhook: parse CA key: %w", err)
	}
	if !caCert.IsCA || time.Now().After(caCert.NotAfter) {
		return nil, fmt.Errorf("webhook: stored CA is not a valid, unexpired CA")
	}
	now := time.Now()
	leafKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("webhook: generate serving key: %w", err)
	}
	dnsNames := []string{
		service,
		fmt.Sprintf("%s.%s", service, namespace),
		fmt.Sprintf("%s.%s.svc", service, namespace),
		fmt.Sprintf("%s.%s.svc.cluster.local", service, namespace),
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: bigSerial(),
		Subject:      pkix.Name{CommonName: dnsNames[2]},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dnsNames,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("webhook: sign serving cert: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(leafKey)})

	dir, err := os.MkdirTemp("", "keyfold-webhook-certs-")
	if err != nil {
		return nil, fmt.Errorf("webhook: cert dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tls.crt"), certPEM, 0o600); err != nil {
		return nil, fmt.Errorf("webhook: write tls.crt: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tls.key"), keyPEM, 0o600); err != nil {
		return nil, fmt.Errorf("webhook: write tls.key: %w", err)
	}
	return &Certs{CAPEM: caPEM, CertDir: dir}, nil
}

func bigSerial() *big.Int {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		// rand.Int only errors if the reader fails; fall back to a
		// timestamp so cert generation still produces a unique-enough
		// serial rather than aborting startup.
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}
