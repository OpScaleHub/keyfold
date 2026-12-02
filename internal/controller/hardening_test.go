// SPDX-License-Identifier: Apache-2.0

package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/sealer"
)

func TestSafeMessage_DropsFieldValues(t *testing.T) {
	err := apierrors.NewInvalid(schema.GroupKind{Kind: "Secret"}, "s",
		field.ErrorList{field.Invalid(field.NewPath("data", "x"), "TOP-SECRET-PLAINTEXT", "bad")})
	msg := safeMessage(err)
	if strings.Contains(msg, "TOP-SECRET-PLAINTEXT") {
		t.Fatalf("status message leaks the field value: %s", msg)
	}
	if !strings.Contains(msg, "data.x") {
		t.Fatalf("status message lost the field path: %s", msg)
	}
	if got := safeMessage(errors.New(strings.Repeat("a", 2000))); len(got) > maxConditionMessage+8 {
		t.Fatalf("message not truncated: %d bytes", len(got))
	}
}

func TestReconcile_LabelsTargetAndCleansUpAfterRename(t *testing.T) {
	gnupgHome := shortTempDir(t)
	fpr := genTestKey(t, gnupgHome)
	t.Setenv("GNUPGHOME", gnupgHome)

	spec, err := sealer.Seal("ns", "app", map[string]string{"K": "v"}, []string{fpr})
	if err != nil {
		t.Fatal(err)
	}
	gs := &gitsecretv1alpha1.GitSecret{
		ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "ns", UID: "uid-1"},
		Spec:       spec,
	}
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(gs).
		WithStatusSubresource(&gitsecretv1alpha1.GitSecret{}).Build()
	r := &GitSecretReconciler{Client: c}
	req := ctrl.Request{NamespacedName: namespacedName("ns", "app")}
	ctx := context.Background()

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var first corev1.Secret
	if err := c.Get(ctx, namespacedName("ns", "app"), &first); err != nil {
		t.Fatal(err)
	}
	if first.Labels[ManagedByLabel] != ManagedByValue {
		t.Fatalf("target Secret not labelled: %v", first.Labels)
	}

	// Rename the target.
	if err := c.Get(ctx, req.NamespacedName, gs); err != nil {
		t.Fatal(err)
	}
	gs.Spec.Target.Name = "app-renamed"
	if err := c.Update(ctx, gs); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var renamed corev1.Secret
	if err := c.Get(ctx, namespacedName("ns", "app-renamed"), &renamed); err != nil {
		t.Fatalf("renamed target not created: %v", err)
	}
	var old corev1.Secret
	if err := c.Get(ctx, namespacedName("ns", "app"), &old); !apierrors.IsNotFound(err) {
		t.Fatalf("old target Secret should be deleted after rename, got err=%v", err)
	}
}
