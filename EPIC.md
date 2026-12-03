## Why
This is a **readiness and improvement initiative**, not a claim that Keyfold already meets CNCF expectations. The aim is a credible, sustainable open-source project with verifiable evidence. Applying to the CNCF Sandbox is an outcome to decide on later, not a deadline.

Keyfold's niche: Git-native, **recoverable**, multi-recipient Kubernetes secrets. Ciphertext lives in Git and is encrypted to several recipients, so losing a cluster or a key is a recoverable event. It is not a runtime secret store.

## Where we stand (verified 2026-12-03)
- Apache-2.0 licence (#129). Signed releases with SLSA provenance and SBOM (#78, #155). kind e2e in CI (#116).
- #159 added: `GOVERNANCE.md`, `MAINTAINERS.md`, `ROADMAP.md`, `ADOPTERS.md`, CODEOWNERS, issue/PR templates, DCO policy, SPDX headers, CodeQL, native fuzzing, OpenSSF Scorecard, the TAG-Security [self-assessment](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/self-assessment.md), the external [audit scope](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/audit-scope.md) and a draft [sandbox application](https://github.com/OpScaleHub/keyfold/blob/main/docs/cncf/sandbox-application.md).
- OpenSSF Scorecard: **7.4**. Weak checks: Code-Review 0, CII-Best-Practices 0, Signed-Releases 0 (provenance assets not where Scorecard looks), Branch-Protection 3, Contributors 3.

## Workstreams
- [ ] 1. Governance & maintainer independence — #161
- [ ] 2. Roadmap, release & support policy — #162 (`ROADMAP.md` already exists from #159)
- [x] 3. Architecture & security boundaries — **already covered, no new issue.** See [architecture/overview](https://github.com/OpScaleHub/keyfold/blob/main/docs/architecture/overview.md), [threat model](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/threat-model.md) (trust boundaries), [disaster recovery](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/disaster-recovery.md) (key loss vs compromise), [recipient lifecycle](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/recipient-lifecycle.md), ADRs 0001–0007 and the self-assessment, from #38, #39, #70, #71, #75. The remaining gap is *independent* verification, which is the external audit scoped in [audit-scope.md](https://github.com/OpScaleHub/keyfold/blob/main/docs/security/audit-scope.md).
- [ ] 4. Real-world adoption evidence — #163
- [ ] 5. Ecosystem positioning & differentiation — #164
- [ ] 6. Contributor & adopter onboarding — #165
- [x] 7. Existing engineering work — reused, see below

## Maintainer-only actions (cannot be done by automation)
- [ ] Register for the OpenSSF Best Practices badge (bestpractices.dev). Lifts `CII-Best-Practices`.
- [ ] Install the DCO GitHub App and make it a required check (#161).
- [ ] Recruit a second maintainer (#161).
- [ ] Commission the external audit (OSTIF / OpenSSF funding route) once 1.0 scope is frozen.

## Related existing work (closed; outcome verified complete)
- #155 release reliability & upgrade guide · #129 licence · #117 re-alignment epic
- #116 kind e2e & examples · #115 landing page · #114 / #113 docs IA, concepts, glossary
- #78 / #73 CI/CD & supply chain · #77 controller hardening · #71 Kubernetes/CRD audit
- #75 / #74 / #70 audit tracks · #38 threat model · #39 disaster recovery · #48 release docs gate

None of these is reopened. Follow-up work that remains is scoped in the child issues above.
