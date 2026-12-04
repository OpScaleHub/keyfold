# Validating admission webhook

Optional. When enabled, `keyfold-controller` also serves a validating
admission webhook for `GitSecret` objects, turning two things that were
conventions into enforced policy (threat-model T11 / invariant #9).

## What it enforces

On every `CREATE` / `UPDATE` of a `GitSecret`:

1. **`spec.recipients` must agree with `encryptedKey`.** The count of fingerprints
   in `spec.recipients` must equal the number of public-key recipients the
   wrapped blob actually has (`sealer.VerifyRecipients`). Without the webhook this
   is only a controller log warning; with it, a mismatch is rejected at admission.
2. **Per-namespace required recipients.** If the object's Namespace carries
   `keyfold.opscalehub.io/required-recipients: "<fpr>,<fpr>"`, every listed
   fingerprint must be present in `spec.recipients` — e.g. to force an offline
   recovery key into every `GitSecret` in `prod`.
3. **Per-namespace allowed recipients.** If the Namespace carries
   `keyfold.opscalehub.io/allowed-recipients: "<fpr>,<fpr>"`, every fingerprint
   in `spec.recipients` must be on that list (required recipients count as
   allowed). On a shared cluster this stops a tenant from wrapping a secret to
   a key the platform has not approved, so what is committed to Git stays
   readable only by the people and controllers that namespace trusts. Combine
   it with RBAC that keeps tenants from editing their own Namespace object.

   Both namespace checks read the fingerprints in `spec.recipients`. On
   their own they trust that list, which check 1 only *counts* against the
   wrapped key (threat T11): an object wrapped to an unapproved key that
   lists approved fingerprints of the same count would pass. Check 4 closes
   that.
4. **Verified recipients** (`webhook.recipientKeyring`). The platform keeps
   a [keyring file](keyring.md) in a ConfigMap in the controller's
   namespace, under the key `keyring.yaml`, listing every key GitSecrets may
   be wrapped to, each with its `publicKey`. The webhook reads the key IDs
   in `encryptedKey`'s packet headers, maps each to a keyring fingerprint
   through that key's primary and subkey IDs, and requires the wrapped set
   to equal `spec.recipients` exactly. It refuses a key not in the keyring,
   a hidden recipient (`--throw-keyids`), a declared recipient the key is
   not wrapped to, and an empty `spec.recipients`. Checks 2 and 3 then
   apply to the real recipients. It fails closed: if the ConfigMap cannot
   be read, admission is denied. The ConfigMap is read with a single GET
   (RBAC scoped to that one name) and parsed again only when it changes.

   Put the ConfigMap where tenants cannot write; it decides which keys are
   trusted for the whole cluster.
5. **Role policy** (needs check 4). Instead of fingerprints, a Namespace can
   name roles from the recipient keyring:
   `keyfold.opscalehub.io/required-roles: recovery` (at least one recipient of
   each listed role) and `keyfold.opscalehub.io/allowed-roles: controller,recovery`
   (every recipient's role must be listed). Rotating a key then changes the
   keyring, not every namespace. A cluster default applies to namespaces that
   set neither role annotation (`webhook.defaultPolicy.requiredRoles` and
   `allowedRoles` in the chart), so a platform that creates many namespaces
   needs no per-namespace annotation at all. A namespace's own role
   annotations replace the default; fingerprint annotations (checks 2 and 3)
   apply in addition. A role policy without a recipient keyring is refused.

With check 4 on, denials name each key's role and user ID from the keyring,
for example `ABCD… (human, Jane Doe <jane@example.com>)`, so a tenant can
tell which key is meant.

   Turning this on (or changing any webhook setting) is a rollout: for up to
   `webhook.preStopSeconds` the old pod still answers some admission calls
   with the old settings while it drains. Wait for the old pod to be gone
   before relying on the new behaviour.

It does **not** decrypt, and it is not on the reconcile path — it only gates
what gets written to the API. The recipient count is read from the wrapped
key's packet headers (`gpg --list-only --list-packets`): no private-key
operation, no gpg-agent, and it works the same whether or not this
controller's own key is among the recipients — so an object sealed for another
cluster, or re-applied during recovery before its rewrap, is admitted on the
same rules and then reported `UnsealFailed` by the controller rather than
rejected at admission.

## Certificates — no cert-manager

The controller keeps a self-signed CA in the Secret `<release>-webhook-ca` in its
own namespace, creating it on first start (keys `ca.crt`, `ca.key`). At every
start it signs a fresh serving certificate (valid for `<service>.<namespace>.svc`)
with that CA, writes it to a tmpfs dir for the webhook server, and the leader
patches the CA into the `ValidatingWebhookConfiguration`'s
`clientConfig.caBundle`. No cert-manager.

Because the CA survives restarts, a restarted, evicted or upgraded pod serves a
certificate the published `caBundle` already trusts: GitSecret writes keep
working while the new pod waits for the leader lease. (Before v0.12.10 the CA
was per pod, and every restart rejected all GitSecret writes until the new CA
was injected, typically for the lease duration of about 30 seconds.)

The only remaining window is a fresh install, between the
`ValidatingWebhookConfiguration` being created (empty `caBundle`) and the first
injection. With `failurePolicy: Fail` writes are rejected then, which is the
safe direction.

To rotate the CA, delete the Secret and restart the controller. Anyone who can
read Secrets in the controller's namespace can read the CA key; the same people
can already read the controller's GPG private key there. If the controller
cannot read or create the Secret (a manual install without that RBAC), it logs
an error and falls back to a per-pod CA, with the restart window above.

**Requires `replicaCount: 1`.** The serving cert is per-pod and the
`ValidatingWebhookConfiguration.caBundle` holds exactly one CA — the elected
leader injects its own. Run more than one replica and the apiserver load-balances
admission calls across pods whose certs the published CA does not vouch for, so
`failurePolicy: Fail` rejects a fraction of `GitSecret` writes. The CA injector is
leader-gated (`internal/webhook.caBundleInjector`) so a mis-scaled deployment is
not also a write-storm on the cluster-scoped config, and the chart refuses
`webhook.enabled` with `replicaCount > 1` outright. Multi-replica webhook HA needs
a shared cert (cert-manager); reconcile HA via leader election is unaffected and
does not need the webhook.

## Enabling it

Helm:

```yaml
# values.yaml
webhook:
  enabled: true
  failurePolicy: Fail   # leave this; the point is to block non-conforming objects
```

This adds the `--enable-webhook` args, a `POD_NAMESPACE` env (downward API), the
webhook `Service`, the `ValidatingWebhookConfiguration`, and RBAC for
`namespaces` (get), `validatingwebhookconfigurations` (get/update) and the CA
Secret.

### The recipient keyring ConfigMap, with GitOps

Keep the keyring file in Git and render the ConfigMap from it, so sealing and
admission read the same file. With kustomize, put the kustomization **in the
same directory as the keyring file** (the default load restrictor refuses `../`
paths), and set the namespace **on the generator**, not as a top-level
`namespace:`, which would also rename any Namespace object in the same
kustomization:

```yaml
# keyfold/kustomization.yaml, next to keyfold/keyring.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
generatorOptions:
  disableNameSuffixHash: true   # the chart value names the ConfigMap exactly
configMapGenerator:
  - name: keyfold-recipient-keyring
    namespace: keyfold-system
    files:
      - keyring.yaml
```

```yaml
# chart values
webhook:
  enabled: true
  recipientKeyring: keyfold-recipient-keyring
```

The webhook re-reads the ConfigMap when it changes; no restart is needed.

Manually: run the controller with `--enable-webhook --webhook-service <svc>
--webhook-config-name <name>` and `POD_NAMESPACE` set; create a `Service` on port
443 → container port 9443 and a `ValidatingWebhookConfiguration` pointing at
`/validate-keyfold-opscalehub-io-v1alpha1-gitsecret` with an empty `caBundle`. For
verified recipients add `--webhook-recipient-keyring <configmap>` and RBAC
allowing `get` on that ConfigMap in `POD_NAMESPACE`.

## Not covered

Matching against a full keyring file / `ClusterKeyring` object (only the simpler
Namespace-annotation form is implemented), and mutating defaults. Keyring-over-HTTP is covered in [keyring.md](keyring.md).
