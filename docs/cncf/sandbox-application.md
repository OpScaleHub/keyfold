# CNCF Sandbox application

**Submitted 2026-12-06: [cncf/sandbox#565](https://github.com/cncf/sandbox/issues/565).**

The answers as filed, kept here so they can be updated if the TOC asks
questions. Each checklist item is marked ✅ ready, 🟡 still improving, or ⛔
blocked on something only the maintainers can do.

## Readiness checklist

| Item | Status | Notes |
|---|---|---|
| Apache-2.0 licence | ✅ | [LICENSE](../../LICENSE), [NOTICE](../../NOTICE); SPDX headers on every Go file, checked in CI |
| Code of conduct | ✅ | CNCF CoC v2.0: [CODE_OF_CONDUCT.md](../../CODE_OF_CONDUCT.md) |
| Governance | ✅ | [GOVERNANCE.md](../../GOVERNANCE.md) |
| Repository age (6+ months, active) | ✅ | Created 2025-05-17 |
| Maintainers file | ✅ | [MAINTAINERS.md](../../MAINTAINERS.md), with the Name / GitHub ID / Company/Organization columns the form requires |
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
| More than one maintainer | 🟡 | Three maintainers since December 2026 all contributing as individuals (OpScaleHub is only the GitHub organisation name, not a company) ([MAINTAINERS.md](../../MAINTAINERS.md)). Most contributions still come from the lead maintainer, so active review by the new maintainers needs to show in the history |
| Adopters | 🟡 | Maintainer-operated: [HVO case study](../case-studies/hvo.md), with drill evidence. Independent adopters are still needed |
| Project presentation | 🟡 | A short talk or recorded demo (a CNCF TAG Security session works well) |
| Artifact Hub listing | ✅ | [Listed](https://artifacthub.io/packages/helm/keyfold/keyfold) under the opscalehub organisation, Verified Publisher and Official badges, granted in [artifacthub/hub#4969](https://github.com/artifacthub/hub/issues/4969) |
| Cloud Native Landscape entry | ✅ | Not listed yet, which the form accepts: the landscape lists projects at about 300 stars or on CNCF acceptance. Entry and outlined SVG logo ready in [landscape.md](landscape.md) |
| General Technical Review, Day 0 | ✅ | [general-technical-review.md](general-technical-review.md) |
| Trademark and accounts transfer | ✅ | Maintainers agree to transfer the name, repository, domain and accounts (2026-12-06). Trademark search: see below |

## Draft answers

The answers follow the fields of the
[application form](https://github.com/cncf/sandbox/blob/main/.github/ISSUE_TEMPLATE/application.yml),
in its order, so they can be pasted field by field. Checked against the form
on 2026-12-06.

### Project summary

Kubernetes secrets kept in Git, encrypted to several independent keys, so
losing a cluster or a key is recoverable.

### Project description

Keyfold keeps Kubernetes secrets in Git, encrypted once to every cluster
that needs them, to the people who maintain them and to an offline recovery
key. A small controller in each cluster turns a `GitSecret` into an ordinary
`Secret`. Adding or replacing a cluster rewraps a 32-byte key instead of
re-encrypting values, and losing a cluster, a controller or any single key
never loses a secret: the repository plus any one remaining key recovers
everything. An optional admission webhook lets a shared cluster restrict, per
namespace, which keys a secret may be sealed to. There is no external store
and no network hop in the decrypt path.

### Project vs reference architecture

✅ A reusable project for general adoption: a CRD, a controller, a CLI and a
Git plugin, installed from a Helm chart or release binaries. It is not tied
to any one company's platform.

### Org repo URL / project repo URL / additional repos

- Org repo: `N/A`. Only this repository is in scope; the `OpScaleHub`
  organisation holds unrelated repositories.
- Project repo: <https://github.com/OpScaleHub/keyfold>.
- Additional repos: none.

### Website URL

<https://keyfold.opscale.ir>

### Roadmap and roadmap context

- [ROADMAP.md](https://github.com/OpScaleHub/keyfold/blob/main/ROADMAP.md)
- Context: v0.12.x completed post-audit hardening and multi-tenant clusters.
  Next is project readiness (more maintainers and adopters), then API
  stability (`GitSecret` to `v1beta1`, envelope format frozen) and, before
  1.0, a second external audit.

### Contributing guide, Code of Conduct, adopters

- <https://github.com/OpScaleHub/keyfold/blob/main/CONTRIBUTING.md>
- <https://github.com/OpScaleHub/keyfold/blob/main/CODE_OF_CONDUCT.md> (CNCF
  Code of Conduct)
- <https://github.com/OpScaleHub/keyfold/blob/main/ADOPTERS.md>

### Maintainers file

<https://github.com/OpScaleHub/keyfold/blob/main/MAINTAINERS.md>. Its table
has the columns the form requires: Name, GitHub ID, Company/Organization.

### Security policy file

<https://github.com/OpScaleHub/keyfold/blob/main/SECURITY.md>. Also the
[self-assessment](../security/self-assessment.md) and the
[threat model](../security/threat-model.md).

### Standard or specification?

Keyfold includes a specification of its own: the envelope format
([docs/reference/format.md](../reference/format.md)), with conformance
vectors in [`spec/vectors/`](../../spec/vectors/) that any sealer or opener
can test against. It is not submitted to a standards body.

### Business product or service to project separation

This project is unrelated to any product or service. It is Apache-2.0, and no
paid product is built on it. Its maintainers also use it on platforms they
run, as one adopter among others.

### Dependency on paid cloud, community and SaaS services

None. Development and CI run on the free tiers of GitHub (Actions, GHCR,
Pages, Discussions). Nothing in the project requires a paid service to build,
test, release or use it.

### Why CNCF?

Secrets are the part of GitOps that most teams still handle outside Git.
Keyfold is a vendor-neutral, Kubernetes-native answer to that, and it relies
on neutral governance and outside security review more than most projects
do. The CNCF gives it both, and connects it with the GitOps tools it plugs
into.

### Benefit to the landscape

A **recoverable**, multi-recipient approach to secrets in Git. It fits the
multi-cluster estates the landscape is moving toward: seal once to N
clusters plus a recovery key, and recover from Git alone. For shared
clusters it adds admission-time control over who a secret is sealed to.

### Cloud native fit

Declarative (a CRD) and reconciled by a controller. It does not depend on
any particular apply path, has no runtime external dependency, runs under
the restricted Pod Security profile, and serves admission from every
replica.

### Cloud native integration

- Any GitOps engine: Argo CD and Flux apply `GitSecret`s like any other
  resource; guides in [docs/guides/argo-cd.md](../guides/argo-cd.md) and
  [examples/flux](../../examples/flux/).
- Kubernetes admission webhooks, owner references, leader election, and
  Helm charts distributed over OCI.

### Cloud native overlap

- **External Secrets Operator** syncs from an external store at runtime.
  Keyfold keeps the source of truth in Git and has no runtime dependency.
  They can be used together.
- **SOPS** (a CNCF Sandbox project) is the closest data model: files
  encrypted to several keys, any one of which decrypts. Keyfold adds its own
  controller and CRD (no GitOps plugin needed), binds each value to the
  object it was sealed for, checks recipients at admission, and adds
  commit-time plaintext guards. See [ecosystem](../ecosystem.md).

### Similar projects

Sealed Secrets, SOPS, External Secrets Operator, git-crypt. The comparison is
in [docs/ecosystem.md](../ecosystem.md).

### Landscape

Not listed yet. The landscape lists open-source projects from about 300
GitHub stars, and CNCF projects on acceptance. The entry and logo are ready
in [landscape.md](landscape.md), under *Provisioning → Security &
Compliance*.

### Insights

Not listed yet. [LFX Insights](https://insights.linuxfoundation.org/) onboards
projects itself; answer "not yet" unless that changes before submission.

### Trademark and accounts / IP policy / project naming

- ✅ Agreed (2026-12-06): the maintainers will donate the name, the
  repository, the release accounts (GHCR, Artifact Hub) and the site. The
  site is `keyfold.opscale.ir`, a subdomain of a maintainer's company
  domain: on acceptance it moves to a domain the Linux Foundation holds (a
  project domain registered for the transfer, or one the CNCF provides), and
  the old address redirects.
- ✅ Follow the CNCF IP Policy: Apache-2.0, DCO on every commit.
- ✅ Name: a web search on 2026-12-06 found no registered "Keyfold"
  trademark, but found the name used by several unrelated projects, some in
  the same field: a password manager, and small open-source API-key vaults
  on GitHub, all newer than this repository (created 2025-05-17). A
  maintainer searched the [USPTO](https://tmsearch.uspto.gov/),
  [EUIPO](https://euipo.europa.eu/eSearch/) and
  [WIPO](https://branddb.wipo.int/) registers on 2026-12-06: no record of
  "Keyfold" in any of them. Decision: keep the name. The Linux Foundation
  reviews it again during onboarding.

### `kube` / `k8s` prefix or suffix?

No. The binaries are named `keyfold`, `keyfold-controller`, `git-keyfold`
and `kubectl-keyfold`; the last follows the kubectl plugin naming
convention and is not the project's name.

### License exception / dependency licences

- No licence exception needed.
- Direct Go dependencies are Apache-2.0, BSD-3-Clause or MIT (controller-
  runtime, client-go, apimachinery, api, logr, golang.org/x/crypto, yaml).
- The controller image runs GnuPG (GPL-3.0) as a separate process from the
  Debian package; it is not linked into Keyfold's code. Mention this in the
  field so it is not a surprise.

### Domain Technical Review

⛔ Not yet. Present to TAG Security and Compliance, and link the Day 0
[General Technical Review](general-technical-review.md), which is drafted.

### Contacts and signatory

Filled in on the application itself (the lead maintainer signs as an
individual). Emails are kept out of this repository.

### CNCF contacts

Optional. ⛔ To be identified, e.g. through TAG Security and Compliance or
TAG App Delivery.

### Additional information

An independent review of v0.11.0 was remediated publicly across v0.11.1 –
v0.12.1, and a second full external audit is planned before 1.0
([audit scope](../security/audit-scope.md)). A one-page visual walkthrough
is at <https://keyfold.opscale.ir/under-the-hood/>.

Since filing, the maintainers ran an end-to-end recoverability study
(v0.12.13) on two separately operated clusters: a separately provisioned
controller recovered every test secret from Git plus its own key, through
restarts, a reinstall and retirement of the old key, and bad keys or
ciphertext failed closed. Hypotheses were fixed in advance; the harness and
sanitized evidence are published. It is maintainer-run, not an independent
audit: <https://keyfold.opscale.ir/research/resilience-recovery/>
([source](../research/resilience-recovery/)).
