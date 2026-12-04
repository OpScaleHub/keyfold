# ADR-0009 — Multi-tenant clusters: one shared controller, policy by namespace

- Status: **Accepted** (2026-12-04). The allow list ships with #198; the
  rest is a supported deployment pattern, not new code.

## Context

Platforms that host many teams on one cluster (internal developer
platforms, SaaS control planes) want each team's secrets to stay that
team's. A keyfold controller has one private key and decrypts every
GitSecret it watches. The question is what keeps tenants apart.

Two protections already exist:

- **Values are bound to where they live.** Each GitSecret value's AAD is
  `<namespace>/<name>/<key>` (see the [format spec](../reference/format.md)).
  A tenant who copies another tenant's GitSecret from Git into their own
  namespace gets an authentication failure, not a Secret.
- **The controller never serves plaintext on request** (ADR-0005). It only
  writes a Secret into the GitSecret's own namespace.

What was missing is control over who a tenant may seal *to*. A tenant
could wrap a secret to an outside key, which then reads it from Git
forever.

We considered:

1. **One controller per tenant**, each with its own key. Limits a key
   compromise to one tenant, but costs a pod per tenant: wasteful on a
   platform with many tenants, and most of its isolation is already
   provided by the AAD binding above.
2. **One controller holding a key per tenant.** The process still holds
   every key, so a compromise of the controller is still total; the gain
   is small for new key-routing code.
3. **Keyrings discovered from the cluster.** Makes the sealer trust
   cluster state tenants may be able to write; an API nobody has asked for
   yet.
4. **One shared controller, with recipient policy per namespace.**

## Decision

Option 4.

- One keyfold controller (the default install) serves every tenant, with
  the admission webhook enabled and `webhook.recipientKeyring` pointing at
  a keyring ConfigMap of every approved key.
- The platform annotates each tenant namespace with
  `keyfold.opscalehub.io/required-recipients` (the recovery key) and
  `keyfold.opscalehub.io/allowed-recipients` (the controller key and that
  tenant's people). The webhook refuses anything else.
- Tenants must not be able to edit their own Namespace objects, or the
  policy is advisory. That is the platform's RBAC, not keyfold's.
- Each tenant keeps a keyring file in its own repository (ADR-0008), so
  the git plugin and GitSecrets use one list per tenant.
- A platform that creates many namespaces sets the policy once, by role,
  as the cluster default (`webhook.defaultPolicy`, since v0.12.10) rather
  than copying fingerprints into every namespace: rotating a key then
  changes only the keyring. Namespaces can still override it with
  `required-roles` and `allowed-roles`.

## Consequences

- No extra pods per tenant.
- On its own, the policy checks the fingerprints a GitSecret *declares*,
  which are only count-checked against the wrapped key (threat T11). Set
  `webhook.recipientKeyring` to a platform-owned keyring ConfigMap and the
  webhook verifies the keys each object is really wrapped to, so the policy
  holds against a deliberate substitution. Multi-tenant installs should
  set it.
- The controller key is shared: if it leaks, every tenant's secrets in Git
  are exposed, as on a single-tenant cluster today. Protect it the same way
  (disaster-recovery and rotation docs) and rotate with `rekey`.
- A platform that needs per-tenant keys anyway can still install the chart
  more than once with `watchNamespaces`; this ADR does not recommend it.
- Options 2 and 3 stay open if adopters bring evidence that the shared key
  is not enough.
