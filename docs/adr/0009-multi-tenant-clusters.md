# ADR-0009 — Multi-tenant clusters: one controller and key per tenant, policy by namespace

- Status: **Accepted** (2026-12-04). The allow list ships with #198; the
  rest is a supported deployment pattern, not new code.

## Context

Platforms that host many teams on one cluster (internal developer
platforms, SaaS control planes) want each team's secrets readable only by
that team, by the platform's recovery key and by a controller that serves
only that team. A single keyfold controller has one private key and
decrypts every GitSecret it watches, so with one controller:

- anyone who can create a GitSecret in any namespace can seal to the shared
  controller key, and
- a compromise of that one key exposes every tenant's secrets from Git
  history.

We considered three directions:

1. **One controller holding many keys**, picking a key per namespace.
   One process still holds every tenant's key, so isolation is no better
   than today, and key routing becomes new security-sensitive code.
2. **Tenant keyrings discovered from the cluster** (a CRD or ConfigMap per
   namespace that the sealer reads). Convenient, but it makes the sealer
   trust cluster state that tenants may be able to write, and it adds an
   API before anyone has asked for it.
3. **One controller per tenant**, each with its own key, confined with
   `watchNamespaces`, plus namespace policy at admission. Everything it
   needs already exists.

## Decision

Option 3.

- Each tenant gets its own controller release (the Helm chart installed
  once per tenant), with its own private key and `watchNamespaces` set to
  that tenant's namespaces. The chart then grants only namespaced RBAC.
- The platform annotates each tenant namespace with
  `keyfold.opscalehub.io/required-recipients` (the recovery key) and
  `keyfold.opscalehub.io/allowed-recipients` (the tenant's controller and
  humans). The admission webhook refuses anything else.
- Tenants must not be able to edit their own Namespace objects, or the
  policy is advisory. That is the platform's RBAC, not keyfold's.
- Each tenant keeps a keyring file in its own repository (ADR-0008), so
  the git plugin and GitSecrets use one list per tenant.

A webhook is cluster-scoped, so one release (the platform's) should run
it with `webhook.enabled: true`; tenant releases leave it off.

## Consequences

- A compromised tenant controller key exposes that tenant only.
- More controller pods: one per tenant. Each is small and idle when
  nothing changes, but a platform with thousands of tenants will feel it.
- Options 1 and 2 stay open. If adopters show that per-tenant pods are too
  costly, or that hand-kept keyrings drift, we revisit with that evidence.
