# External security audit: scope and reviewer guide

This is the starting brief for the next full external audit, planned before
1.0 (see the [roadmap](../../ROADMAP.md)). It tells a reviewer what to look
at, in what order, and how to run everything. The
[self-assessment](self-assessment.md) and the
[threat model](threat-model.md) are the background reading.

## Target

- **Repository:** <https://github.com/OpScaleHub/keyfold>, at a tagged
  release agreed when the engagement starts.
- **Size:** about 9,500 lines of non-test Go, plus a Helm chart and a CRD.
- **Previous review:** an independent review of v0.11.0, remediated in
  v0.11.1 – v0.12.1. Findings and fixes are in the
  [CHANGELOG](../../CHANGELOG.md). The new review should re-check those
  areas, but its main job is the code as it ships.

## Priorities

| Priority | Area | Code | Questions to answer |
|---|---|---|---|
| 1 | Envelope cryptography and AAD binding | `crypto/`, `internal/sealer` | Can a ciphertext be opened for another object, namespace, key or repository? Is anything malleable? Are nonces always unique? |
| 1 | Key wrapping and gpg integration | `internal/gpgutil` | Can recipient handling be confused (short IDs, case, subkeys, revoked keys)? Can gpg output or exit codes be misread? Are resource limits enforced? |
| 1 | Controller unseal path | `internal/controller`, `cmd/keyfold-controller` | Can plaintext or key material reach logs, Events, `status` or metrics? Can a `GitSecret` make the controller write to a Secret it shouldn't? |
| 1 | Plaintext-in-Git prevention | `internal/cli/hooks.go`, `internal/cli/verify.go`, `internal/gitutil` | Can a commit, a path name, a config change or a crafted ref get plaintext past `pre-commit`, `pre-push` or `verify`? |
| 2 | Admission webhook | `internal/webhook` | Can webhook validation and controller behaviour disagree? Can the namespace recipient policy be bypassed? |
| 2 | CLI input parsing | `cmd/keyfold` (`strictyaml.go`, `keyring.go`, `recipients.go`) | YAML confusion, remote keyring fetching (TLS and redirects), path handling. |
| 2 | Sealing console | `cmd/keyfold/ui.go`, `ui.html` | Cross-origin requests, DNS rebinding, resource exhaustion, and whether anything secret is kept. |
| 3 | Helm chart and RBAC | `charts/keyfold` | Least privilege, NetworkPolicy correctness, the public-key publishing job. |
| 3 | Release supply chain | `.github/workflows/release.yml` | Can provenance, signatures or the SBOM be forged or skipped? |

## Out of scope

These are non-goals in [threat model §5](threat-model.md#5-non-goals):

- A malicious cluster administrator.
- A compromised operator workstation.
- Undoing historical exposure after a key compromise.
- Hiding that a secret exists or its shape.

The [known open items](threat-model.md#6-known-open-items) are already
documented. Findings that extend them are welcome, but they are not new
issues in themselves.

## Running it

```bash
go build ./...
REQUIRE_GPG_TESTS=1 go test -race ./...          # full suite, real git + gpg
go test ./crypto -run '^$' -fuzz FuzzOpenRejectsGarbage -fuzztime 5m
test/e2e/e2e.sh                                   # kind cluster, Pod Security restricted
```

Fuzz targets, all run weekly in CI:
- `FuzzOpenRejectsGarbage` and `FuzzXChaCha20Poly1305RoundTrip` (`crypto`)
- `FuzzPatternMatch` (`internal/config`)
- `FuzzCheckYAML` (`cmd/keyfold`)
- `FuzzParseK8sManifest` (`internal/cli`)
- `FuzzParseRecipientRoles` (`api/v1alpha1`)

## Deliverables we ask for

- Findings with severity, affected versions and a reproduction, reported
  privately as described in [SECURITY.md](../../SECURITY.md).
- A public report after fixes ship. The project will publish it with a
  remediation table, as CNCF projects usually do.

## Funding and logistics

CNCF projects can request audits through the
[OSTIF](https://ostif.org/) programme once they're accepted. Before then the
project arranges reviews itself. A maintainer is the point of contact for
the duration.
