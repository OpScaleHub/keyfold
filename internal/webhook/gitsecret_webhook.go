// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	gitsecretv1alpha1 "github.com/OpScaleHub/keyfold/api/v1alpha1"
	"github.com/OpScaleHub/keyfold/internal/gpgutil"
	"github.com/OpScaleHub/keyfold/internal/keyring"
	"github.com/OpScaleHub/keyfold/internal/sealer"
)

// WebhookPath is where the ValidatingWebhookConfiguration must point.
const WebhookPath = "/validate-keyfold-opscalehub-io-v1alpha1-gitsecret"

// RequiredRecipientsAnnotation, when set on a Namespace, lists GPG
// fingerprints (comma-separated) that every GitSecret in that namespace
// must include in spec.recipients -- e.g. to force an offline recovery key
// into every production object.
const RequiredRecipientsAnnotation = "keyfold.opscalehub.io/required-recipients"

// AllowedRecipientsAnnotation, when set on a Namespace, lists the only GPG
// fingerprints (comma-separated) a GitSecret in that namespace may be
// wrapped to. It is the counterpart of RequiredRecipientsAnnotation and is
// meant for shared clusters: a tenant cannot add a key the platform has
// not approved, so a secret committed to Git stays readable only by the
// people and controllers that namespace trusts. Unset means no limit.
const AllowedRecipientsAnnotation = "keyfold.opscalehub.io/allowed-recipients"

// RequiredRolesAnnotation and AllowedRolesAnnotation are the role-based
// form of the two annotations above (comma-separated roles: human,
// controller, recovery, deprecated). Roles are read from the webhook's
// recipient keyring, so rotating a key changes the keyring, not every
// namespace. A namespace with either one set ignores the cluster default.
const (
	RequiredRolesAnnotation = "keyfold.opscalehub.io/required-roles"
	AllowedRolesAnnotation  = "keyfold.opscalehub.io/allowed-roles"
)

// verifyRecipients is swappable in tests (the real one shells out to gpg).
var verifyRecipients = sealer.VerifyRecipients

// GitSecretValidator is the validating admission handler for GitSecret.
type GitSecretValidator struct {
	client  client.Client
	decoder admission.Decoder
	opts    *Options
}

// SetupWithManager registers the validator on mgr's webhook server.
// keyringConfigMap, if set, names a ConfigMap in namespace whose keyring
// file is used to verify which keys each encryptedKey is wrapped to.
// requiredRoles and allowedRoles are the cluster default role policy.
func SetupWithManager(mgr ctrl.Manager, namespace, keyringConfigMap string, requiredRoles, allowedRoles []string) error {
	o := &Options{DefaultRequiredRoles: requiredRoles, DefaultAllowedRoles: allowedRoles}
	if keyringConfigMap != "" {
		o.Keyring = &RecipientKeyring{Reader: mgr.GetAPIReader(), Namespace: namespace, Name: keyringConfigMap}
	}
	if (requiredRoles != nil || allowedRoles != nil) && o.Keyring == nil {
		return fmt.Errorf("a default role policy needs a recipient keyring (--webhook-recipient-keyring)")
	}
	v := &GitSecretValidator{
		client:  mgr.GetClient(),
		decoder: admission.NewDecoder(mgr.GetScheme()),
		opts:    o,
	}
	mgr.GetWebhookServer().Register(WebhookPath, &admission.Webhook{Handler: v})
	return nil
}

// Handle implements admission.Handler.
func (v *GitSecretValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	if req.Operation != "CREATE" && req.Operation != "UPDATE" {
		return admission.Allowed("")
	}
	var gs gitsecretv1alpha1.GitSecret
	if err := v.decoder.Decode(req, &gs); err != nil {
		return admission.Errored(400, fmt.Errorf("decode GitSecret: %w", err))
	}
	if err := validateWith(ctx, v.client, v.opts, &gs); err != nil {
		return admission.Denied(err.Error())
	}
	return admission.Allowed("")
}

// validate is the pure policy check, separated from the admission plumbing
// so it is directly unit-testable.
func validate(ctx context.Context, c client.Client, gs *gitsecretv1alpha1.GitSecret) error {
	return validateWith(ctx, c, nil, gs)
}

// Options configures the validator beyond the namespace annotations.
type Options struct {
	// Keyring, if set, verifies which keys each encryptedKey is wrapped to.
	Keyring *RecipientKeyring
	// DefaultRequiredRoles and DefaultAllowedRoles apply to namespaces that
	// set neither role annotation. nil means no default. They need Keyring.
	DefaultRequiredRoles []string
	DefaultAllowedRoles  []string
}

// validateWith is validate with optional recipient verification: when kr
// is set, the keys encryptedKey is really wrapped to must equal the
// declared spec.recipients, so the namespace policy below applies to the
// actual recipients rather than to what the object claims.
func validateWith(ctx context.Context, c client.Client, o *Options, gs *gitsecretv1alpha1.GitSecret) error {
	if o == nil {
		o = &Options{}
	}
	if err := sealer.ValidateSpec(gs.Spec); err != nil {
		return err
	}
	// 1. spec.recipients must agree with the wrapped blob -- promotes the
	//    controller's reconcile-time warning (sealer.VerifyRecipients) to a
	//    hard admission reject.
	if err := verifyRecipients(gs.Spec); err != nil {
		return fmt.Errorf("spec.recipients does not match encryptedKey: %w", err)
	}

	// With a recipient keyring, the declared list must be exactly the keys
	// the blob is wrapped to; idx then also names keys and gives roles.
	var idx *keyring.Index
	if o.Keyring != nil {
		var err error
		if idx, err = o.Keyring.verifyWrapped(ctx, gs); err != nil {
			return err
		}
	}
	describe := func(fprs []string) string {
		out := make([]string, len(fprs))
		for i, f := range fprs {
			out[i] = f
			if idx != nil {
				out[i] = idx.Describe(f)
			}
		}
		return strings.Join(out, ", ")
	}

	// 2. The namespace's recipient policy, if any.
	policy, err := namespacePolicy(ctx, c, gs.Namespace)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, r := range gs.Spec.Recipients {
		have[strings.ToUpper(r)] = true
	}
	var missing []string
	for _, r := range policy.required {
		if !have[strings.ToUpper(r)] {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("namespace %q requires recipient(s) missing from spec.recipients: %s",
			gs.Namespace, describe(missing))
	}
	if policy.allowed != nil {
		var extra []string
		for _, r := range gs.Spec.Recipients {
			if !policy.allowed[strings.ToUpper(r)] {
				extra = append(extra, r)
			}
		}
		if len(extra) > 0 {
			return fmt.Errorf("namespace %q does not allow recipient(s) %s (see the %s annotation on the namespace)",
				gs.Namespace, describe(extra), AllowedRecipientsAnnotation)
		}
	}

	// 3. Role policy: the namespace's role annotations, else the cluster
	//    default. Roles come from the verified keyring, so it is required.
	reqRoles, allowRoles, source := policy.requiredRoles, policy.allowedRoles, "namespace "+gs.Namespace
	if reqRoles == nil && allowRoles == nil {
		reqRoles, allowRoles, source = o.DefaultRequiredRoles, o.DefaultAllowedRoles, "the cluster default policy"
	}
	if reqRoles == nil && allowRoles == nil {
		return nil
	}
	if idx == nil {
		return fmt.Errorf("%s sets a role-based recipient policy, which needs the webhook's recipient keyring (webhook.recipientKeyring) to know each key's role", source)
	}
	roleOf := map[string]bool{}
	for _, r := range gs.Spec.Recipients {
		roleOf[idx.Role[strings.ToUpper(r)]] = true
	}
	var missingRoles []string
	for _, r := range reqRoles {
		if !roleOf[r] {
			missingRoles = append(missingRoles, r)
		}
	}
	if len(missingRoles) > 0 {
		return fmt.Errorf("%s requires a recipient with role(s) %s; spec.recipients has none", source, strings.Join(missingRoles, ", "))
	}
	if allowRoles != nil {
		ok := map[string]bool{}
		for _, r := range allowRoles {
			ok[r] = true
		}
		var extra []string
		for _, r := range gs.Spec.Recipients {
			if !ok[idx.Role[strings.ToUpper(r)]] {
				extra = append(extra, idx.Describe(r))
			}
		}
		if len(extra) > 0 {
			return fmt.Errorf("%s allows only recipients with role(s) %s; not allowed: %s", source, strings.Join(allowRoles, ", "), strings.Join(extra, ", "))
		}
	}
	return nil
}

// recipientPolicy is a namespace's recipient rules. allowed is nil when the
// namespace sets no allow list.
type recipientPolicy struct {
	required      []string
	allowed       map[string]bool
	requiredRoles []string // nil when the annotation is unset
	allowedRoles  []string
}

func namespacePolicy(ctx context.Context, c client.Client, namespace string) (recipientPolicy, error) {
	var p recipientPolicy
	if c == nil {
		return p, nil
	}
	var ns corev1.Namespace
	if err := c.Get(ctx, types.NamespacedName{Name: namespace}, &ns); err != nil {
		if apierrors.IsNotFound(err) {
			return p, nil
		}
		return p, fmt.Errorf("look up namespace %q: %w", namespace, err)
	}
	var err error
	if p.required, err = fingerprintList(ns, RequiredRecipientsAnnotation); err != nil {
		return p, err
	}
	allowed, err := fingerprintList(ns, AllowedRecipientsAnnotation)
	if err != nil {
		return p, err
	}
	if p.requiredRoles, err = roleList(ns, RequiredRolesAnnotation); err != nil {
		return p, err
	}
	if p.allowedRoles, err = roleList(ns, AllowedRolesAnnotation); err != nil {
		return p, err
	}
	if allowed != nil {
		p.allowed = map[string]bool{}
		for _, f := range allowed {
			p.allowed[strings.ToUpper(f)] = true
		}
		// A required recipient is allowed by definition; listing it twice
		// is not something an operator should have to remember.
		for _, f := range p.required {
			p.allowed[strings.ToUpper(f)] = true
		}
	}
	return p, nil
}

// fingerprintList parses a comma-separated fingerprint annotation. It
// returns nil when the annotation is absent or empty.
func fingerprintList(ns corev1.Namespace, key string) ([]string, error) {
	raw := strings.TrimSpace(gitsecretv1alpha1.Annotation(ns.Annotations, key))
	if raw == "" {
		return nil, nil
	}
	var out []string
	for _, f := range strings.Split(raw, ",") {
		if f = strings.TrimSpace(f); f != "" {
			if !gpgutil.ValidFingerprint(f) {
				return nil, fmt.Errorf("namespace %q annotation %s has an invalid entry %q (want a full 40/64-hex GPG fingerprint) -- fix the annotation", ns.Name, key, f)
			}
			out = append(out, f)
		}
	}
	return out, nil
}

// roleList parses a comma-separated role annotation; nil when unset.
func roleList(ns corev1.Namespace, key string) ([]string, error) {
	raw := strings.TrimSpace(gitsecretv1alpha1.Annotation(ns.Annotations, key))
	if raw == "" {
		return nil, nil
	}
	return ParseRoles(raw, fmt.Sprintf("namespace %q annotation %s", ns.Name, key))
}

// ParseRoles parses a comma-separated role list; what names the source in
// errors.
func ParseRoles(raw, what string) ([]string, error) {
	out := []string{}
	for _, r := range strings.Split(raw, ",") {
		if r = strings.TrimSpace(r); r == "" {
			continue
		}
		if !keyring.ValidRole(r) {
			return nil, fmt.Errorf("%s has an unknown role %q (human|controller|recovery|deprecated)", what, r)
		}
		out = append(out, r)
	}
	return out, nil
}
