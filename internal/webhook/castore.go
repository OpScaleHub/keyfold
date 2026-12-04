// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// CA Secret data keys.
const (
	caCertKey = "ca.crt"
	caKeyKey  = "ca.key"
)

// LoadOrCreateCA returns the webhook CA kept in Secret namespace/name,
// creating it on first start. Two pods starting at once both try to
// create it; the loser reads the winner's. A Secret that exists but holds
// no usable CA is an error, not something to overwrite silently.
func LoadOrCreateCA(ctx context.Context, c client.Client, namespace, name string) (certPEM, keyPEM []byte, err error) {
	get := func() ([]byte, []byte, error) {
		var s corev1.Secret
		if err := c.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &s); err != nil {
			return nil, nil, err
		}
		crt, key := s.Data[caCertKey], s.Data[caKeyKey]
		if len(crt) == 0 || len(key) == 0 {
			return nil, nil, fmt.Errorf("webhook: Secret %s/%s lacks %s/%s; delete it to have a new CA generated", namespace, name, caCertKey, caKeyKey)
		}
		return crt, key, nil
	}
	crt, key, err := get()
	if err == nil || !apierrors.IsNotFound(err) {
		return crt, key, err
	}
	crt, key, err = NewCA()
	if err != nil {
		return nil, nil, err
	}
	s := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: namespace, Name: name,
			Labels: map[string]string{"app.kubernetes.io/managed-by": "keyfold-controller", "app.kubernetes.io/component": "webhook-ca"},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{caCertKey: crt, caKeyKey: key},
	}
	if err := c.Create(ctx, s); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return get()
		}
		return nil, nil, fmt.Errorf("webhook: create CA Secret %s/%s: %w", namespace, name, err)
	}
	return crt, key, nil
}
