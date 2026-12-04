# ADR-0006 — Admission webhook: self-signed, single replica, never decrypts

- Status: **Accepted** (webhook since v0.8; no-decrypt fix in the Keyfold release)

## Context

An optional validating webhook enforces two policies: the declared recipient
count matches the wrapped key, and a Namespace's required recipients are
present. Webhooks usually pull in cert-manager, and run on every write.

## Decision

- The controller mints a **self-signed CA** and patches it into its
  `ValidatingWebhookConfiguration` (leader-gated). No cert-manager. Since
  v0.12.10 the CA is kept in a Secret in the controller's namespace and each
  start signs a new serving certificate with it, so a restart does not break
  admission (a per-pod CA did, until the new leader injected it).
- Consequently the webhook required **one replica**; the chart refused
  `webhook.enabled` with `replicaCount > 1`. (Lifted in v0.12.11, see
  Consequences.)
- The webhook reads only packet headers (`gpg --list-only --list-packets`): no
  private-key operation on the admission path, same result whether or not the
  object is wrapped to this cluster.
- `failurePolicy: Fail` — non-conforming objects are blocked.

## Consequences

- One less dependency; a brief window after install where writes are rejected
  until the CA is injected (the safe direction).
- Multi-replica webhook HA needed a shared certificate. The persisted CA is
  one: every replica's serving cert chains to the published CA, and since
  v0.12.11 the chart allows `replicaCount > 1` with the webhook (with a
  PodDisruptionBudget and a strict no-fallback flag). This supersedes the
  one-replica part of the decision above.
- The recipient check is a count, not per-fingerprint authentication.
