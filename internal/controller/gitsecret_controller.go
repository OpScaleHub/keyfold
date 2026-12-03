// SPDX-License-Identifier: Apache-2.0

// Package controller reconciles GitSecret objects (api/v1alpha1) into
// plain Kubernetes Secrets. All the actual cryptography lives in
// internal/sealer, kept deliberately free of any controller-runtime/client
// dependency so it stays unit-testable without a fake apiserver; this file
// is the thin Kubernetes-facing wrapper around it.
package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/sealer"
)

// conditionReady is the standard "did the last reconcile succeed" status
// condition type, mirrored on every GitSecret this controller manages.
const conditionReady = "Ready"

// GitSecretReconciler decrypts GitSecret objects into Kubernetes Secrets.
// It never clones a repo or makes an outbound network call: every input
// (ciphertext, recipients) already arrived as part of the GitSecret object
// itself via the normal apply path (a GitOps tool, kubectl, ...), and the only secret this process itself needs is its own
// GPG private key, imported once at startup (see
// cmd/keyfold-controller).
type GitSecretReconciler struct {
	client.Client
	// Reader, if set, is an uncached reader (mgr.GetAPIReader()). The
	// manager's Secret cache only holds Secrets carrying ManagedByLabel, so
	// a pre-existing unlabelled Secret with the target's name (a collision,
	// or one to adopt) is only visible through it. Nil falls back to Client.
	Reader client.Reader
}

// ManagedByLabel/ManagedByValue mark every Secret this controller writes.
// The controller's Secret informer is restricted to this label so it does
// not cache every Secret in the cluster (threat T9).
const (
	ManagedByLabel = "app.kubernetes.io/managed-by"
	ManagedByValue = "keyfold-controller"
)

func (r *GitSecretReconciler) reader() client.Reader {
	if r.Reader != nil {
		return r.Reader
	}
	return r.Client
}

// Reconcile implements the controller-runtime reconcile loop: fetch the
// GitSecret, unseal it, and create/update its target Secret to match.
func (r *GitSecretReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var gs gitsecretv1alpha1.GitSecret
	if err := r.Get(ctx, req.NamespacedName, &gs); err != nil {
		if apierrors.IsNotFound(err) {
			// Deleted -- nothing to do. The target Secret is owned via
			// controller reference (see below), so garbage collection
			// already handles cleanup; we don't need to reconcile a
			// deletion path by hand.
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, fmt.Errorf("get GitSecret: %w", err)
	}

	// Snapshot the status as it stands in etcd. Every status write below
	// is gated on this actually changing something meaningful: an
	// unconditional Status().Update returns straight back through this
	// controller's own GitSecret watch as an Update event and re-enqueues
	// the object, so a per-reconcile timestamp bump would reconcile the
	// object forever (once per watch round-trip, one etcd write each).
	origStatus := gs.Status.DeepCopy()

	targetName := gs.Spec.Target.Name
	if targetName == "" {
		targetName = gs.Name
	}
	// status.TargetName records the Secret actually written; it only moves
	// on success, so a rename that fails part-way still knows which old
	// Secret to clean up on the next attempt.
	if gs.Status.TargetName == "" {
		gs.Status.TargetName = targetName
	}

	// Mirror the declared recipient set into status regardless of what
	// happens below, so `kubectl get gitsecret` shows who can decrypt an
	// object even while it is failing to reconcile.
	gs.Status.Recipients = gs.Spec.Recipients
	gs.Status.RecipientCount = len(gs.Spec.Recipients)
	gs.Status.SourceRevision = gitsecretv1alpha1.Annotation(gs.Annotations, gitsecretv1alpha1.SourceRevisionAnnotation)
	if err := sealer.VerifyRecipients(gs.Spec); err != nil {
		// Non-fatal: the authoritative recipient set is the blob itself,
		// which the decrypt path below uses directly. A mismatch just
		// means spec.recipients is stale/wrong as documentation -- worth
		// a warning, not a reconcile failure.
		logger.Info("spec.recipients does not match encryptedKey", "gitsecret", req.NamespacedName, "reason", err.Error())
	}

	data, unsealErr := sealer.Unseal(gs.Namespace, gs.Name, gs.Spec)
	if unsealErr != nil {
		logger.Error(unsealErr, "unseal failed", "gitsecret", req.NamespacedName)
		r.setCondition(&gs, metav1.ConditionFalse, "UnsealFailed", safeMessage(unsealErr))
		if statusErr := r.persistStatus(ctx, &gs, origStatus); statusErr != nil {
			logger.Error(statusErr, "failed to record UnsealFailed status")
		}
		// Do not requeue tightly on a decrypt failure -- it will not
		// resolve itself without a spec or key-material change, both of
		// which already trigger a new reconcile via the watch. A wrong
		// recipient/expired key is an operator problem, not a transient
		// one; retrying every few seconds would just spam logs.
		return ctrl.Result{}, nil
	}

	// Guard against silently clobbering a Secret this GitSecret does not
	// own. CreateOrUpdate on its own will happily adopt an ownerless Secret
	// with a colliding name -- clearing its data, replacing it with this
	// object's, and attaching an owner reference so it is deleted with the
	// GitSecret. Only take over such a Secret when the operator has opted in
	// with spec.target.adopt; otherwise report the collision and leave it
	// untouched.
	var existing corev1.Secret
	exists := false
	getErr := r.reader().Get(ctx, types.NamespacedName{Namespace: gs.Namespace, Name: targetName}, &existing)
	switch {
	case getErr == nil:
		exists = true
		owner := metav1.GetControllerOf(&existing)
		ownedByThis := owner != nil && owner.Kind == "GitSecret" && owner.Name == gs.Name && owner.UID == gs.UID
		if !ownedByThis && ownedByLegacyNamesake(owner, gs.Name) {
			// Migration from the pre-rename API group: the same object,
			// re-applied under the new group, takes over the Secret its
			// predecessor created. The old controller reference is dropped
			// in the same write that applies this object's data (below), so
			// there is no half-adopted intermediate state.
			existing.OwnerReferences = withoutOwner(existing.OwnerReferences, owner.UID)
			logger.Info("adopting target Secret from pre-rename GitSecret", "gitsecret", req.NamespacedName, "secret", targetName, "legacyAPIVersion", owner.APIVersion)
			ownedByThis = true
		}
		if !ownedByThis && !gs.Spec.Target.Adopt {
			msg := fmt.Sprintf("Secret/%s already exists and is not managed by this GitSecret; set spec.target.adopt to take it over", targetName)
			logger.Info("target Secret conflict", "gitsecret", req.NamespacedName, "secret", targetName)
			gs.Status.ObservedGeneration = gs.Generation
			r.setCondition(&gs, metav1.ConditionFalse, "TargetConflict", msg)
			if statusErr := r.persistStatus(ctx, &gs, origStatus); statusErr != nil {
				logger.Error(statusErr, "failed to record TargetConflict status")
			}
			return ctrl.Result{}, nil
		}
	case !apierrors.IsNotFound(getErr):
		return r.failTransient(ctx, &gs, origStatus, "TargetReadFailed", fmt.Errorf("get target Secret: %w", getErr))
	}

	secretWritten, err := r.applyTarget(ctx, &gs, targetName, data, exists, &existing)
	if err != nil {
		logger.Error(err, "failed to create/update target Secret")
		if apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
			// The apiserver rejected the Secret itself (e.g. a kubernetes.io/tls
			// type missing tls.key): retrying cannot help until the spec
			// changes, which re-triggers reconcile through the watch.
			_, _ = r.failTransient(ctx, &gs, origStatus, "ApplyRejected", err)
			return ctrl.Result{}, nil
		}
		return r.failTransient(ctx, &gs, origStatus, "ApplyFailed", err)
	}
	if secretWritten {
		logger.Info("target Secret synced", "gitsecret", req.NamespacedName, "secret", targetName)
	}

	// spec.target.name changed: remove the previous target, but only if it
	// is still controlled by this exact GitSecret.
	if prev := origStatus.TargetName; prev != "" && prev != targetName {
		if err := r.deleteOwnedSecret(ctx, &gs, prev); err != nil {
			return r.failTransient(ctx, &gs, origStatus, "CleanupFailed", fmt.Errorf("delete previous target Secret/%s: %w", prev, err))
		}
		logger.Info("deleted previous target Secret after rename", "gitsecret", req.NamespacedName, "secret", prev)
	}

	gs.Status.TargetName = targetName
	gs.Status.ObservedGeneration = gs.Generation
	gs.Status.SyncedKeys = len(data)
	r.setCondition(&gs, metav1.ConditionTrue, "Synced", fmt.Sprintf("decrypted %d key(s) into Secret/%s", len(data), targetName))
	// Refresh LastSyncTime only when this reconcile actually did something
	// -- wrote the target Secret, or moved a status field. A steady-state
	// reconcile (nothing drifted, spec unchanged) must not write, or the
	// write re-triggers the next reconcile (see origStatus above).
	if secretWritten || statusMeaningfullyChanged(origStatus, &gs.Status) {
		now := metav1.Now()
		gs.Status.LastSyncTime = &now
		if err := r.Status().Update(ctx, &gs); err != nil {
			if apierrors.IsConflict(err) {
				// The object moved on since we read it (often our own
				// earlier status write): retry against the fresh copy
				// rather than logging an error.
				return ctrl.Result{Requeue: true}, nil
			}
			return ctrl.Result{}, fmt.Errorf("update GitSecret status: %w", err)
		}
	}

	return ctrl.Result{}, nil
}

// applyTarget creates or updates the target Secret in a single write and
// reports whether anything was written.
func (r *GitSecretReconciler) applyTarget(ctx context.Context, gs *gitsecretv1alpha1.GitSecret, name string, data map[string]string, exists bool, existing *corev1.Secret) (bool, error) {
	secret := existing.DeepCopy()
	if !exists {
		secret = &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: gs.Namespace}}
	}
	before := secret.DeepCopy()

	if secret.Labels == nil {
		secret.Labels = map[string]string{}
	}
	secret.Labels[ManagedByLabel] = ManagedByValue
	typ := gs.Spec.Target.Type
	if typ == "" {
		typ = corev1.SecretTypeOpaque
	}
	if exists && secret.Type != "" && secret.Type != typ {
		// Secret.type is immutable once created.
		return false, fmt.Errorf("Secret/%s has type %q but spec.target.type is %q; type is immutable -- delete the Secret to change it", name, secret.Type, typ)
	}
	secret.Type = typ
	// Always mirror exactly: drop any key injected out-of-band.
	secret.Data = make(map[string][]byte, len(data))
	for k, v := range data {
		secret.Data[k] = []byte(v)
	}
	secret.StringData = nil
	if err := controllerutil.SetControllerReference(gs, secret, r.Client.Scheme()); err != nil {
		return false, err
	}

	if !exists {
		return true, r.Create(ctx, secret)
	}
	if equality.Semantic.DeepEqual(before.Data, secret.Data) &&
		equality.Semantic.DeepEqual(before.Labels, secret.Labels) &&
		equality.Semantic.DeepEqual(before.OwnerReferences, secret.OwnerReferences) {
		return false, nil
	}
	return true, r.Update(ctx, secret)
}

// deleteOwnedSecret deletes Secret name if this GitSecret controls it.
func (r *GitSecretReconciler) deleteOwnedSecret(ctx context.Context, gs *gitsecretv1alpha1.GitSecret, name string) error {
	var old corev1.Secret
	if err := r.reader().Get(ctx, types.NamespacedName{Namespace: gs.Namespace, Name: name}, &old); err != nil {
		return client.IgnoreNotFound(err)
	}
	owner := metav1.GetControllerOf(&old)
	if owner == nil || owner.Kind != "GitSecret" || owner.UID != gs.UID {
		return nil
	}
	return client.IgnoreNotFound(r.Delete(ctx, &old, client.Preconditions{UID: &old.UID}))
}

// failTransient records Ready=False for an error expected to clear on its
// own and returns it so the reconcile is retried with backoff -- a stale
// Ready=True must never outlive a failing reconcile.
func (r *GitSecretReconciler) failTransient(ctx context.Context, gs *gitsecretv1alpha1.GitSecret, orig *gitsecretv1alpha1.GitSecretStatus, reason string, err error) (ctrl.Result, error) {
	gs.Status.ObservedGeneration = gs.Generation
	r.setCondition(gs, metav1.ConditionFalse, reason, safeMessage(err))
	if statusErr := r.persistStatus(ctx, gs, orig); statusErr != nil {
		log.FromContext(ctx).Error(statusErr, "failed to record status", "reason", reason)
	}
	return ctrl.Result{}, err
}

// maxConditionMessage bounds what goes into .status (and so into anything
// that reads it).
const maxConditionMessage = 512

// safeMessage renders err for .status. An apiserver StatusError is reduced
// to its reason and the offending field paths -- never the field values,
// which for a Secret write could echo plaintext (invariant I3).
func safeMessage(err error) string {
	var se apierrors.APIStatus
	if errors.As(err, &se) {
		st := se.Status()
		msg := "apiserver: " + string(st.Reason)
		if st.Details != nil {
			var fields []string
			for _, c := range st.Details.Causes {
				fields = append(fields, string(c.Type)+" "+c.Field)
			}
			if len(fields) > 0 {
				msg += " (" + strings.Join(fields, "; ") + ")"
			}
		}
		return truncate(msg)
	}
	return truncate(err.Error())
}

func truncate(s string) string {
	if len(s) > maxConditionMessage {
		return s[:maxConditionMessage] + "…"
	}
	return s
}

// ownedByLegacyNamesake reports whether owner is a GitSecret of the
// pre-rename API group with the given name. Only that exact predecessor --
// same namespace (owner references are namespace-local), same name, same
// kind -- is adopted without spec.target.adopt.
func ownedByLegacyNamesake(owner *metav1.OwnerReference, name string) bool {
	return owner != nil && owner.Kind == "GitSecret" && owner.Name == name &&
		strings.HasPrefix(owner.APIVersion, gitsecretv1alpha1.LegacyGroup+"/")
}

func withoutOwner(refs []metav1.OwnerReference, uid types.UID) []metav1.OwnerReference {
	out := refs[:0:0]
	for _, ref := range refs {
		if ref.UID != uid {
			out = append(out, ref)
		}
	}
	return out
}

// persistStatus writes gs.Status only if it differs from orig in a field
// that matters (everything except LastSyncTime). It is how every failure
// path records its condition without the write re-triggering the reconcile
// on repeat -- an UnsealFailed object whose spec has not changed reconciles
// once, writes the condition, and then stays quiet until something changes.
func (r *GitSecretReconciler) persistStatus(ctx context.Context, gs *gitsecretv1alpha1.GitSecret, orig *gitsecretv1alpha1.GitSecretStatus) error {
	if !statusMeaningfullyChanged(orig, &gs.Status) {
		return nil
	}
	return r.Status().Update(ctx, gs)
}

// statusMeaningfullyChanged reports whether b differs from a in a way worth
// persisting. LastSyncTime is deliberately excluded: it is only ever set
// alongside a real change, so comparing it would defeat the point.
func statusMeaningfullyChanged(a, b *gitsecretv1alpha1.GitSecretStatus) bool {
	if a.ObservedGeneration != b.ObservedGeneration ||
		a.SyncedKeys != b.SyncedKeys ||
		a.RecipientCount != b.RecipientCount ||
		a.SourceRevision != b.SourceRevision ||
		a.TargetName != b.TargetName ||
		!slices.Equal(a.Recipients, b.Recipients) {
		return true
	}
	if len(a.Conditions) != len(b.Conditions) {
		return true
	}
	for i := range a.Conditions {
		x, y := a.Conditions[i], b.Conditions[i]
		if x.Type != y.Type || x.Status != y.Status || x.Reason != y.Reason ||
			x.Message != y.Message || x.ObservedGeneration != y.ObservedGeneration {
			return true
		}
	}
	return false
}

func (r *GitSecretReconciler) setCondition(gs *gitsecretv1alpha1.GitSecret, status metav1.ConditionStatus, reason, message string) {
	meta := metav1.Condition{
		Type:               conditionReady,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: gs.Generation,
	}
	setStatusCondition(&gs.Status.Conditions, meta)
}

// setStatusCondition mirrors k8s.io/apimachinery/pkg/api/meta's
// SetStatusCondition (not imported directly to avoid pulling in the whole
// meta package for one helper): replaces an existing condition of the same
// Type in place, preserving LastTransitionTime unless Status actually
// changed, or appends a new one.
func setStatusCondition(conditions *[]metav1.Condition, newCond metav1.Condition) {
	if conditions == nil {
		return
	}
	for i, existing := range *conditions {
		if existing.Type != newCond.Type {
			continue
		}
		if existing.Status == newCond.Status {
			newCond.LastTransitionTime = existing.LastTransitionTime
		} else {
			newCond.LastTransitionTime = metav1.Now()
		}
		(*conditions)[i] = newCond
		return
	}
	newCond.LastTransitionTime = metav1.Now()
	*conditions = append(*conditions, newCond)
}

// SetupWithManager wires the reconciler into mgr, watching GitSecret
// objects and the Secrets they own (so an external edit/delete of the
// target Secret gets corrected on the next reconcile, same self-healing
// property ArgoCD's own automated sync already relies on elsewhere in this
// stack).
func (r *GitSecretReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&gitsecretv1alpha1.GitSecret{}).
		Owns(&corev1.Secret{}).
		Complete(r)
}

// namespacedName is a small convenience used by tests.
func namespacedName(namespace, name string) types.NamespacedName {
	return types.NamespacedName{Namespace: namespace, Name: name}
}
