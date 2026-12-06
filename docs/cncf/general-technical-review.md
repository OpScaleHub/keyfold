# General Technical Review: Day 0 (Sandbox)

Keyfold's answers to the Day 0 ("planning phase") part of the CNCF
[General Technical Review](https://github.com/cncf/toc/blob/main/operations/project-reviews/general-technical-questions.md).
The Sandbox application links this page from its "Domain Technical Review"
field. Answers link to the documents that hold the detail rather than
repeating them.

## Scope

**Vision and goals.** Kubernetes secrets that live in Git, readable in
review, and that survive the loss of any one key, controller or cluster.
Secrets are encrypted to several independent recipients, so recovery needs
the repository plus any one remaining key.

**Primary use cases.**
- GitOps for secrets: seal a `GitSecret`, review and merge it, let Argo CD,
  Flux or `kubectl apply` deliver it, and have a controller write the
  `Secret`.
- Several clusters from one repository: seal once to N cluster keys; adding
  or replacing a cluster rewraps a key, without re-encrypting values.
- Disaster recovery from Git alone with an offline recovery key, rehearsed
  in CI by [`examples/drills/recovery.sh`](../../examples/drills/), and
  demonstrated end-to-end on two clusters in the maintainer-run
  [v0.12.13 resilience study](../research/resilience-recovery/).

**Additional use cases.** Encrypted files in any Git repository
(`git keyfold`, outside Kubernetes); shared clusters where an admission
webhook restricts, per namespace, which keys a secret may be sealed to
([ADR-0009](../adr/0009-multi-tenant-clusters.md)).

**Out of scope.** A runtime secret store or Vault replacement, dynamic or
leased secrets, defending against a malicious cluster administrator or a
compromised operator workstation, and hiding key names or recipient counts.
See the [threat model's non-goals](../security/threat-model.md).

**Roadmap process.** [ROADMAP.md](../../ROADMAP.md) is phased (readiness,
API stability, 1.0). Items come from issues, adopter feedback and audit
findings, and are discussed in issues and pull requests;
[GOVERNANCE.md](../../GOVERNANCE.md) describes decisions and the path from
contributor to reviewer to maintainer.

**Target personas.** Platform engineers who run GitOps for one or more
clusters; application teams who own the secrets of their own namespaces;
security reviewers who need to see who can decrypt what.

**Organisations that benefit.** Any organisation running Kubernetes through
GitOps, especially platform-engineering teams with several clusters or
shared multi-tenant clusters, and those that must show recoverability of
secrets.

**End-user research.** A field evaluation on a multi-tenant cluster drove
the v0.12.x work (verified recipients, role policy, admission availability);
see the [case study](../case-studies/hvo.md). No formal survey yet.

## Usability

**How personas interact.** People use the `keyfold` CLI (seal, list and
change recipients, rekey), `kubectl keyfold` and `git keyfold`. Clusters see
only the `GitSecret` resource and the `Secret` it produces. Platform teams
configure the Helm chart and namespace annotations.

**UX and UI.** Command-line only. Every command says what it changes and
whether it rewraps, rekeys or needs a rotation
([recipient lifecycle](../security/recipient-lifecycle.md)). Status
conditions and events on the `GitSecret` explain failures without exposing
values.

**Integration in production.** Argo CD and Flux ([guide](../guides/argo-cd.md),
[example](../../examples/flux/)), Prometheus metrics, Kubernetes admission
and leader election, GitHub Actions for CI checks
([ci-verify](../guides/ci-verify.md)).

## Design

**Principles.** Several independent keys instead of one; no network hop and
no repository access in the decrypt path; no endpoint that returns plaintext
([ADR-0005](../adr/)); every value bound to its namespace, name and key;
fail closed. Architecture: [overview](../architecture/overview.md) and the
[visual walkthrough](https://keyfold.opscale.ir/under-the-hood/).

**Environments.** The same chart serves every environment. A trial runs on
kind with one replica and no webhook; production typically enables the
webhook with a recipient keyring, two replicas and the PodDisruptionBudget.

**Service dependencies in the cluster.** Only the Kubernetes API server. No
cert-manager, database or external store.

**Identity and access management.** Who can decrypt is decided by GPG keys:
a `GitSecret` opens only for the recipients it was sealed to. In the cluster,
the controller runs with a dedicated service account and narrow RBAC; the
webhook can require, per namespace or cluster-wide, which keys and roles a
secret may be sealed to.

**Sovereignty.** Everything stays in the user's own Git repository and
cluster. No third-party service, telemetry or call home.

**Compliance.** Keyfold keeps secrets out of plaintext in Git and records
who can decrypt each one in review. It does not claim any certification;
the [self-assessment](../security/self-assessment.md) maps its controls.

**High availability.** Secrets already written keep working if the
controller is down. With `replicaCount: 2`, every replica serves admission
and one leader reconciles; a persisted webhook CA keeps admission valid
through restarts, upgrades and drains
([admission webhook](../architecture/admission-webhook.md)).

**Resources.** Default requests are 50m CPU and 32Mi memory, with a 128Mi
memory limit; one GPG process per reconcile.

**Storage.** No persistent volume. An `emptyDir` holds the isolated
GNUPGHOME; the controller key and the webhook CA live in Secrets.

**API design.**
- One namespaced CRD, `GitSecret` (`keyfold.opscale.ir/v1alpha1`). Spec
  carries the ciphertext, the wrapped key and the recipient fingerprints;
  status carries conditions and the source commit.
- Defaults: the controller only, webhook off. Reasonable production
  additions: `webhook.enabled`, `webhook.recipientKeyring`, a cluster
  default policy, and `replicaCount: 2`.
- No calls to cloud providers. Admission uses a `ValidatingWebhookConfiguration`.
- Supported Kubernetes versions are in [RELEASES.md](../../RELEASES.md).
- Versioning: `v1alpha1` today; the roadmap moves to `v1beta1` with a
  conversion webhook. Breaking changes are listed in
  [UPGRADING.md](../../UPGRADING.md) and the [CHANGELOG](../../CHANGELOG.md).

**Release process.** Semantic versions; tags on `main` build signed
binaries, image and chart with SLSA provenance and an SBOM. Policy in
[RELEASES.md](../../RELEASES.md), runbook in
[releasing.md](../maintainers/releasing.md).

## Installation

**Install and initialise.** One Helm command
(`helm install keyfold oci://ghcr.io/opscalehub/charts/keyfold`), then a
controller key: the [quickstart](../getting-started/quickstart.md) takes about
ten minutes on kind.

**Validate the installation.** `kubectl get gitsecret` shows `READY=True`
for a sealed test secret, and the `Secret` appears next to it. The project's
own kind end-to-end suite ([test/e2e](../../test/e2e/)) runs on every pull
request.

## Security

**Self-assessment.** [docs/security/self-assessment.md](../security/self-assessment.md).

**Cloud Native Security Tenets.**
- Secure by default: restricted Pod Security profile, read-only root
  filesystem, non-root, no plaintext in logs, events, status or metrics,
  webhook `failurePolicy: Fail`.
- Loosening defaults: running without the webhook, or without a recipient
  keyring (count check only), is documented with what each exposes in
  [admission-webhook.md](../architecture/admission-webhook.md) and the chart
  values.

**Security hygiene.** CodeQL on every commit, weekly fuzzing, OpenSSF
Scorecard and Best Practices badge, Dependabot, DCO, pinned base images,
an independent audit of v0.11.0 remediated in public
([audit](../audit/)). [SECURITY.md](../../SECURITY.md) covers reporting.

**Features that would be a risk if unmaintained.** The envelope format and
the GPG integration: both have a written spec, conformance vectors and fuzz
targets, so a regression shows up in CI.

**Least privilege.** The controller reads `GitSecret`s and namespaces and
writes only the `Secret`s it owns; extra permissions exist only for leader
election, events, the webhook configuration's CA bundle and its own CA
Secret. The chart can restrict it to listed namespaces (`watchNamespaces`).

**Certificate rotation.** The webhook generates its own CA (kept in
`<release>-webhook-ca`) and a serving certificate per pod start; rotate the
CA by deleting that Secret and restarting, as described in
[admission-webhook.md](../architecture/admission-webhook.md).

**Supply chain.** Signed image and chart, SLSA provenance for every binary,
SBOMs, checksums and `gh attestation verify`; see
[SECURITY.md](../../SECURITY.md#verifying-a-release).
