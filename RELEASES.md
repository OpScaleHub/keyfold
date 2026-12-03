# Release, support and compatibility policy

This page explains how Keyfold is versioned and released, what is supported,
and what you can expect when something breaks. It describes current practice,
not aspirations. Keyfold is a small project with three maintainers
([MAINTAINERS.md](MAINTAINERS.md)), so every expectation below is best-effort.

## Maturity

| Component | Status |
|---|---|
| `GitSecret` API (`keyfold.opscalehub.io/v1alpha1`) | **Alpha.** It can change between minor releases. Every change is documented in [UPGRADING.md](UPGRADING.md). |
| Controller and Helm chart | Pre-1.0. Used in production by the maintainer ([ADOPTERS.md](ADOPTERS.md)); no independent production adopters yet. |
| CLI, git hooks, `kubectl keyfold` | Pre-1.0. The command surface is stable in practice; flags can still change in a minor release. |
| Envelope format (v2, XChaCha20-Poly1305) | Stable. The reader keeps accepting older envelope versions; see [ADR-0003](docs/adr/0003-multi-recipient-envelope.md). |

Keyfold has **not** had an independent security audit yet. The planned scope
is in [docs/security/audit-scope.md](docs/security/audit-scope.md).

## Versioning

Keyfold uses [Semantic Versioning](https://semver.org/).

- **Before 1.0 (now):**
  - A **minor** release (`0.x.0`) may contain breaking changes.
  - A **patch** release (`0.x.y`) contains only fixes and never needs a migration.
- **From 1.0:**
  - Breaking changes to the CLI, the envelope format or a `v1` API need a new major version.
  - Alpha and beta APIs follow the Kubernetes [deprecation policy](https://kubernetes.io/docs/reference/using-api/deprecation-policy/).

The Helm chart version moves with the application version.

## Cadence

There is no fixed calendar. A release is cut when there is something worth
shipping. Security fixes are released as soon as they are ready, not batched.

## How breaking changes are communicated

Every breaking change is listed in three places:

1. The [CHANGELOG](CHANGELOG.md), under a **Breaking** heading.
2. [UPGRADING.md](UPGRADING.md), with the exact migration steps.
3. The GitHub release notes.

Where possible a release first adds the new behaviour next to the old one with
a deprecation warning, and removes the old behaviour in a later minor release.
`git-secret-server` was removed this way: deprecated, then removed after
v0.10.0.

## Supported versions and fixes

| Line | Bug fixes | Security fixes |
|---|---|---|
| Latest minor (currently 0.12.x) | Yes | Yes |
| Previous minors | No, upgrade instead | Only for critical issues, case by case |

Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).
Target response times are best-effort, not an SLA:
- acknowledgement within a few working days;
- a fix or a mitigation plan agreed with the reporter.

## Compatibility

| | Supported | How it is checked |
|---|---|---|
| Kubernetes | **1.34 or newer** (`kubeVersion: ">=1.34.0-0"` in the chart) | The kind end-to-end job runs against 1.34 on every code change ([ci.yml](.github/workflows/ci.yml)). Newer versions are expected to work through client-go 0.37 but are not tested in CI. |
| Helm | 3.x | Chart lint and render checks in CI. |
| Controller images | linux/amd64, linux/arm64 | Multi-arch image build at release time. |
| CLI (`keyfold`, `git-keyfold`, `kubectl-keyfold`) | linux, darwin (amd64 and arm64); windows/amd64 | Unit tests on Linux and macOS in CI. The Windows binaries are built at release but not tested. |
| Go (building from source) | The version in `go.mod` or newer | CI |
| GnuPG (git hooks, recipients) | 2.2 or newer | CI uses the runner's GnuPG 2.x |

When the oldest tested Kubernetes version reaches upstream end of life, it is
dropped in the next minor release and noted in the CHANGELOG.

## Verifying a release

Every release ships:
- `.sha256` checksums;
- SLSA build provenance, which `gh attestation verify` can check, plus the
  same provenance as `*.sigstore.json` bundles attached to the release for
  offline verification;
- cosign-signed container images and Helm chart;
- an SPDX SBOM.

[SECURITY.md](SECURITY.md#verifying-a-release) has the commands.

## Is Keyfold a fit for you?

Keyfold is a good fit if:
- your secrets should live in Git next to the manifests;
- several people or clusters must be able to decrypt;
- losing a cluster or a single key must not mean losing the secrets.

It is not a runtime secret store: no dynamic secrets, no leasing, no decrypt
API ([ADR-0005](docs/adr/0005-no-decrypt-endpoint.md)).

Given the alpha API and a small maintainer team, pin a version and read
UPGRADING.md before each minor upgrade.
