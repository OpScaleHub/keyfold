# CNCF Sandbox application: working draft

A draft of the answers for the CNCF Sandbox application (filed as an issue
in [cncf/sandbox](https://github.com/cncf/sandbox)). Each item is marked
✅ ready, 🟡 needs work, or ⛔ blocked on something only the maintainers can
do. Don't submit until there are no ⛔ items and the
[roadmap's](../../ROADMAP.md) "project readiness" exit criteria are met.

## Readiness checklist

| Item | Status | Notes |
|---|---|---|
| Apache-2.0 licence | ✅ | [LICENSE](../../LICENSE), [NOTICE](../../NOTICE); SPDX headers on every Go file, checked in CI |
| Code of conduct | ✅ | CNCF CoC v2.0: [CODE_OF_CONDUCT.md](../../CODE_OF_CONDUCT.md) |
| Governance | ✅ | [GOVERNANCE.md](../../GOVERNANCE.md) |
| Maintainers file | ✅ | [MAINTAINERS.md](../../MAINTAINERS.md) |
| Contributing guide | ✅ | [CONTRIBUTING.md](../../CONTRIBUTING.md), with DCO sign-off |
| Security policy and self-assessment | ✅ | [SECURITY.md](../../SECURITY.md), [self-assessment](../security/self-assessment.md), [threat model](../security/threat-model.md) |
| Roadmap | ✅ | [ROADMAP.md](../../ROADMAP.md) |
| Release, support and compatibility policy | ✅ | [RELEASES.md](../../RELEASES.md); release runbook in [docs/maintainers/releasing.md](../maintainers/releasing.md) |
| Ecosystem positioning | ✅ | [docs/ecosystem.md](../ecosystem.md) |
| Contributor onboarding | ✅ | [Code tour](../contributing/architecture-tour.md), a five-minute kind trial, `good first issue` labels, Discussions enabled |
| Signed releases, provenance, SBOM | ✅ | See [SECURITY.md](../../SECURITY.md#verifying-a-release) |
| OpenSSF Scorecard | 🟡 | 8.2 on 2026-12-03 (from 7.4 earlier the same day). Signed-Releases rises as releases with provenance bundles (v0.12.2+) replace older ones in its window; CodeQL now runs on every commit. Code-Review and Contributors rise only with reviewed PRs and outside contributors over time |
| OpenSSF Best Practices badge | ✅ | [Passing](https://www.bestpractices.dev/projects/17431), 2026-12-03 |
| DCO enforcement | ✅ | [DCO GitHub App](https://github.com/apps/dco) installed; `DCO` is a required status check on `main` (2026-12-03) |
| More than one maintainer | 🟡 | Three maintainers since December 2026, one independent ([MAINTAINERS.md](../../MAINTAINERS.md)). Most contributions still come from the lead maintainer, so active review by the new maintainers needs to show in the history |
| Adopters | 🟡 | Maintainer-operated: [HVO case study](../case-studies/hvo.md), with drill evidence. Independent adopters are still needed |
| Project presentation | 🟡 | A short talk or recorded demo (a CNCF TAG Security session works well) |
| Artifact Hub listing | ✅ | [Listed](https://artifacthub.io/packages/helm/keyfold/keyfold) under the opscalehub organisation, Verified Publisher ; Official badge requested in [artifacthub/hub#4969](https://github.com/artifacthub/hub/issues/4969) |
| Trademark and accounts transfer | 🟡 | Confirm that "keyfold" and the domain can move to the Linux Foundation |

## Draft answers

**Project name:** keyfold

**Project description (≤100 words):** keyfold keeps Kubernetes secrets in
Git, encrypted once to every cluster that needs them and to an offline
recovery key. A small controller in each cluster turns them into ordinary
`Secret`s. Adding or replacing a cluster rewraps a key instead of
re-encrypting values. Losing a cluster, a controller or any single key never
loses a secret: the repository plus any one remaining key recovers
everything. It is a CRD and a controller, with no external store and no
network hop in the decrypt path.

**Org repo / website:** <https://github.com/OpScaleHub/keyfold>,
<https://keyfold.opscale.ir>

**Roadmap:** [ROADMAP.md](../../ROADMAP.md)

**Contributing guide:** [CONTRIBUTING.md](../../CONTRIBUTING.md)

**Code of conduct:** CNCF Code of Conduct v2.0

**Adopters:** [ADOPTERS.md](../../ADOPTERS.md)

**Maintainers:** [MAINTAINERS.md](../../MAINTAINERS.md)

**Security policy / self-assessment:** [SECURITY.md](../../SECURITY.md),
[self-assessment](../security/self-assessment.md)

**Why CNCF?** Secrets are the part of GitOps that most teams still handle
outside Git. keyfold is a vendor-neutral, Kubernetes-native answer to that,
and it relies on neutral governance and outside security review more than
most projects do. CNCF membership gives it both, and connects it with the
GitOps tools it plugs into.

**Benefit to the landscape:** keyfold adds a **recoverable**,
multi-recipient approach to secrets in Git. The model fits the multi-cluster
estates the landscape is moving toward: seal once to N clusters plus a
recovery key, and recover from Git.

**Cloud-native fit:** keyfold is declarative (a CRD) and reconciled by a
controller. It doesn't depend on any particular apply path, has no runtime
external dependency, and supports a restricted Pod Security profile.

**Cloud-native integration:**
- It works with any GitOps engine: Argo CD and Flux apply `GitSecret`s like
  any other resource.
- It uses Kubernetes admission webhooks, owner references and the Helm and
  OCI distribution model.

**Overlap with existing CNCF projects:**
- **External Secrets Operator** syncs from an external store at runtime.
  keyfold keeps the source of truth in Git and has no runtime dependency.
  They can be used together.
- **SOPS** (a CNCF Sandbox project) is the closest data model: files
  encrypted to several keys, any one of which decrypts. keyfold adds its own
  controller and CRD (no GitOps plugin needed), binds each value to the object
  it was sealed for, and adds commit-time plaintext guards. See
  [ecosystem](../ecosystem.md) for the full comparison.

**Similar projects:** Sealed Secrets (Bitnami), SOPS, External Secrets
Operator, git-crypt.

**Landscape:** to be added under *Provisioning → Security & Compliance*. The
PR to cncf/landscape is still to do.

**Business / product separation:** the project is Apache-2.0, and no paid
product is built on it. Any future commercial offering would stay separate
from the project.

**Community size:** 🟡 fill in at submission time: stars, forks,
contributors and known adopters.

**Project champions / TOC contacts:** 🟡 to be identified, e.g. through TAG
Security or TAG App Delivery.

**Additional information:** an independent review of v0.11.0 was remediated
publicly across v0.11.1 – v0.12.1, and a second full external audit is
planned before 1.0 ([audit scope](../security/audit-scope.md)).
