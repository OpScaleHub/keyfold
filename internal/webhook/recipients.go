// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"github.com/OpScaleHub/keyfold/internal/keyring"
)

// RecipientKeyringKey is the ConfigMap data key holding the keyring file.
const RecipientKeyringKey = "keyring.yaml"

// RecipientKeyring verifies which keys a GitSecret's encryptedKey is really
// wrapped to, against a keyring file in a ConfigMap the platform controls.
// Without it the webhook can only count recipients (threat T11).
//
// The ConfigMap is read with a direct GET, so the controller needs no
// cluster-wide ConfigMap watch, and the parsed index is reused until the
// ConfigMap's resourceVersion changes.
type RecipientKeyring struct {
	Reader    client.Reader
	Namespace string
	Name      string

	mu    sync.Mutex
	rv    string
	index *keyring.Index
}

func (k *RecipientKeyring) load(ctx context.Context) (*keyring.Index, error) {
	var cm corev1.ConfigMap
	if err := k.Reader.Get(ctx, types.NamespacedName{Namespace: k.Namespace, Name: k.Name}, &cm); err != nil {
		return nil, fmt.Errorf("read recipient keyring ConfigMap %s/%s: %w", k.Namespace, k.Name, err)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.index != nil && k.rv == cm.ResourceVersion {
		return k.index, nil
	}
	raw, ok := cm.Data[RecipientKeyringKey]
	if !ok {
		return nil, fmt.Errorf("recipient keyring ConfigMap %s/%s has no %q key", k.Namespace, k.Name, RecipientKeyringKey)
	}
	entries, err := keyring.Parse(k.Namespace+"/"+k.Name, []byte(raw))
	if err != nil {
		return nil, err
	}
	idx, err := keyring.KeyIDIndex(entries)
	if err != nil {
		return nil, err
	}
	k.index, k.rv = idx, cm.ResourceVersion
	return idx, nil
}

// recipientKeyIDs is swappable in tests.
var recipientKeyIDs = gpgutil.RecipientKeyIDs

// verifyWrapped checks that encryptedKey is wrapped to exactly the keys
// spec.recipients declares, each of which must be in the keyring.
func (k *RecipientKeyring) verifyWrapped(ctx context.Context, gs *gitsecretv1alpha1.GitSecret) (*keyring.Index, error) {
	if len(gs.Spec.Recipients) == 0 {
		return nil, fmt.Errorf("spec.recipients is empty; with recipient verification on, a GitSecret must declare its recipients (re-seal it with a current keyfold)")
	}
	idx, err := k.load(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := recipientKeyIDs([]byte(gs.Spec.EncryptedKey))
	if err != nil {
		return nil, fmt.Errorf("read encryptedKey recipients: %w", err)
	}
	wrapped := map[string]bool{}
	for _, id := range ids {
		if id == "0000000000000000" {
			return nil, fmt.Errorf("encryptedKey has a hidden recipient (--throw-keyids); recipients must be visible to be verified")
		}
		fpr, ok := idx.ByKeyID[id]
		if !ok {
			return nil, fmt.Errorf("encryptedKey is wrapped to key ID %s, which is not in the recipient keyring", id)
		}
		wrapped[fpr] = true
	}
	declared := map[string]bool{}
	for _, r := range gs.Spec.Recipients {
		declared[strings.ToUpper(r)] = true
	}
	var notWrapped, undeclared []string
	for f := range declared {
		if !wrapped[f] {
			notWrapped = append(notWrapped, f)
		}
	}
	for f := range wrapped {
		if !declared[f] {
			undeclared = append(undeclared, f)
		}
	}
	sort.Strings(notWrapped)
	sort.Strings(undeclared)
	names := func(fprs []string) string {
		out := make([]string, len(fprs))
		for i, f := range fprs {
			out[i] = idx.Describe(f)
		}
		return strings.Join(out, ", ")
	}
	var problems []string
	if len(undeclared) > 0 {
		problems = append(problems, "encryptedKey is wrapped to "+names(undeclared)+", not listed in spec.recipients")
	}
	if len(notWrapped) > 0 {
		problems = append(problems, "spec.recipients lists "+names(notWrapped)+", which encryptedKey is not wrapped to")
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	if len(ids) != len(declared) {
		return nil, fmt.Errorf("encryptedKey has %d recipient packets for %d declared recipients", len(ids), len(declared))
	}
	return idx, nil
}
