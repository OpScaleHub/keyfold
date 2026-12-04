# keyfold security self-assessment

This follows the CNCF TAG Security
[self-assessment template](https://github.com/cncf/tag-security/blob/main/community/assessments/guide/self-assessment.md).
It summarises; the detail lives in the [threat model](threat-model.md), the
[design rationale](design-rationale.md) and the [ADRs](../adr/README.md).

| | |
|---|---|
| **Software** | <https://github.com/OpScaleHub/keyfold> |
| **Security provider?** | Yes. keyfold's purpose is to protect secret values. |
| **Languages** | Go |
| **SBOM** | SPDX, attached to every GitHub release (`keyfold-sbom.spdx.json`); images also carry an SBOM attestation |
| **Security docs** | [SECURITY.md](../../SECURITY.md), [threat model](threat-model.md), [design rationale](design-rationale.md), [recipient lifecycle](recipient-lifecycle.md), [disaster recovery](disaster-recovery.md) |
| **Last reviewed** | 2026-12-04 (v0.12.8) |

## Overview

keyfold stores Kubernetes secrets in Git, encrypted. Each value is encrypted
once with a random content key. That key is then wrapped (GPG public-key
encryption) to every recipient that should be able to read it: the
controller in each target cluster, and an offline recovery key. A
controller in the cluster unwraps the key and writes a Kubernetes `Secret`.

### Background

GitOps puts the desired state of a cluster in Git, but secret values can't
go there in plaintext. Existing tools either encrypt to a single
cluster-held key, which is lost along with the cluster, or move secrets to an
external store, which adds a runtime dependency. keyfold's design goal is
**recoverability**: losing a cluster, a controller or any one key must not
lose a secret, and adding a cluster must not require re-encrypting values.

### Actors

| Actor | What it is | Isolation |
|---|---|---|
| `keyfold` CLI | Seals values into `GitSecret` manifests; rewraps recipients | Runs on an operator's machine with their GPG keyring. Never needs cluster credentials. |
| `git-keyfold` | Encrypts whole files in a repository; Git hooks refuse plaintext | Runs on a developer machine and in CI |
| `kubectl-keyfold` | Value-level encryption inside ordinary `Secret` manifests | Runs on a developer machine |
| `keyfold-controller` | Reconciles `GitSecret` → `Secret` | One Deployment per cluster. It holds only its own private key, in an ephemeral `GNUPGHOME`. Runs restricted, non-root, read-only root filesystem, with an optional NetworkPolicy. |
| Admission webhook | Validates `GitSecret` structure and recipient policy | Inside the controller process; it never decrypts |
| Sealing console (optional) | A web form that produces `GitSecret` manifests | A separate Deployment with public keys only. It can't decrypt ([ADR 0005](../adr/0005-no-decrypt-endpoint.md)). |

### Actions

1. **Seal:** the CLI generates a content key, encrypts each value with
   XChaCha20-Poly1305 (AAD = namespace/name/key), and wraps the content key
   to each recipient's public key.
2. **Commit and apply:** the `GitSecret` (ciphertext only) goes through Git
   review and reaches the cluster through any apply path.
3. **Admit:** the webhook checks structure, limits and namespace recipient
   policy.
4. **Unseal:** the controller unwraps the content key with its own key,
   decrypts each value bound to the object's identity, and writes the
   `Secret` with an owner reference.
5. **Rewrap:** adding or removing a recipient rewraps only the content key;
   values are never re-encrypted.

### Goals

The invariants are listed in full in [threat model §4](threat-model.md#4-security-invariants). The main ones:

- Plaintext never appears in Git, logs, Events, `status` or metrics.
- A ciphertext decrypts only for the object, namespace and key it was sealed
  for.
- The controller decrypts only what is wrapped to its own key, and holds no
  master key.
- The repository plus any one authorised private key is enough to recover
  every secret.

### Non-goals

- Defending against a malicious cluster administrator, or a compromised
  operator workstation.
- Undoing historical exposure after a key compromise: Git history is
  immutable.
- Hiding that a secret exists, its key names or its recipient count.

See [threat model §5](threat-model.md#5-non-goals).

## Self-assessment use

This document is the project's own view. It is not an audit, and it does
not replace one. It's meant to help an external reviewer, the CNCF TOC
or an adopter understand the design and where to look first. The
[audit scope](audit-scope.md) document turns it into a work plan for the
next external review.

## Security functions and features

| Critical (break one and secrets are exposed) | Where |
|---|---|
| Authenticated encryption with identity-bound AAD | `crypto/`, `internal/sealer` |
| Content-key wrapping and recipient validation (full fingerprints only) | `internal/gpgutil`, `internal/sealer` |
| Plaintext-in-Git prevention: `pre-commit`, `pre-push`, `verify` | `internal/cli/hooks.go`, `internal/cli/verify.go` |
| No plaintext in controller logs, Events or `status` | `internal/controller` |
| Controller key handling (ephemeral `GNUPGHOME`, no decrypt endpoint) | `cmd/keyfold-controller` |

| Security-relevant (strengthens the posture) | Where |
|---|---|
| Admission webhook limits and namespace recipient policy (required and allowed sets, on declared fingerprints) | `internal/webhook` |
| Format spec with conformance vectors, checked by the project's own tests | `docs/reference/format.md`, `spec/vectors`, `crypto/vectors_test.go` |
| Recipient roles (`controller`, `recovery`) and the recovery-key invariant | `api/v1alpha1/recipientroles.go` |
| Strict YAML parsing (one document, no duplicate keys or aliases, size caps) | `cmd/keyfold/strictyaml.go` |
| Sealing console Host/Origin checks and CSP | `cmd/keyfold/ui.go` |
| Optional NetworkPolicy; restricted Pod Security; authenticated metrics | `charts/keyfold`, `internal/metricsauth` |

## Project compliance

keyfold doesn't claim compliance with any specific standard (FIPS, PCI-DSS,
SOC 2 and so on). Its cryptography comes from Go's standard library and
`golang.org/x/crypto` (XChaCha20-Poly1305) and from GnuPG (key wrapping).

## Secure development practices

- **Development pipeline:**
  - Every change goes through a pull request.
  - CI builds and tests on Linux, macOS and Windows, with the race detector,
    and runs GPG-backed tests for real.
  - An end-to-end suite runs on kind, under Pod Security `restricted`.
  - `govulncheck` and Trivy scan every change.
  - CodeQL (`security-extended`) runs on every Go change.
  - OpenSSF Scorecard runs weekly.
  - Native Go fuzzing of every untrusted-input parser runs weekly.
  - Dependabot keeps Go modules and actions current; every action is pinned
    to a commit SHA, and each workflow job gets only the token permissions it needs.
- **Releases:**
  - Binaries carry SLSA build provenance.
  - Images and the Helm chart are cosign-signed (keyless) with provenance
    and SBOM attestations.
  - An SPDX SBOM is attached to each release.
  - [SECURITY.md](../../SECURITY.md#verifying-a-release) shows how to verify
    each of these.
- **Communication channels:**
  - Issues and pull requests on GitHub are the public channel.
  - Security reports go through GitHub private vulnerability reporting.
- **Ecosystem:** keyfold is a CRD and a controller, and works with any apply
  path: Argo CD, Flux, `kubectl` or Helm.

## Security issue resolution

- **Reporting:**
  - Use [GitHub private vulnerability reporting](https://github.com/OpScaleHub/keyfold/security/advisories/new),
    as described in [SECURITY.md](../../SECURITY.md).
  - Reports are acknowledged within a few working days, and a disclosure
    timeline is agreed with the reporter.
  - Reporters are credited in the advisory unless they ask not to be.
- **Patching:** fixes ship as patch releases. Severity determines whether a
  fix ships alone (v0.11.1 shipped only the High findings of the v0.11.0
  review) or with others.
- **Incident response:**
  - The maintainers triage the report and confirm it against a reproduction.
  - They fix it in a private fork or advisory, release, and publish a GitHub
    Security Advisory with the affected and fixed versions.

## Appendix

- **Known issues over time:**
  - An independent review of v0.11.0 reported several High, Medium and Low
    findings. All are fixed in v0.11.1 – v0.12.1.
  - A maintainer review of the fixes found two more issues, fixed in v0.12.1.
  - The [CHANGELOG](../../CHANGELOG.md) has the full list.
- **OpenSSF Best Practices:** not yet applied for; it's on the
  [roadmap](../../ROADMAP.md).
- **Case studies:** none published yet; see [ADOPTERS.md](../../ADOPTERS.md).
- **Related projects:**
  - **Sealed Secrets** encrypts to a single cluster-held key, without
    multi-recipient recovery.
  - **SOPS** encrypts files with KMS, age or PGP, but has no in-cluster
    controller of its own.
  - **External Secrets Operator** syncs from an external store, so it adds a
    runtime dependency that keyfold avoids.
  - keyfold's distinguishing property is
    recoverability: seal once to many recipients, and recover from Git plus
    any one key ([design rationale](design-rationale.md)).
