# Keyfold resilience & recoverability study

**Status: Gate 4 complete (evidence, cleanup, documents). Awaiting Gate 5
publication review.** Nothing here has been published.

Can a separately provisioned Keyfold controller recover encrypted Secrets
without the original controller's private key? Tested in two independent
clusters on Keyfold v0.12.13, 2026-12-06. Short answer: yes, in both. Read
[executive-summary.md](executive-summary.md) first.

| Document | Content |
|---|---|
| [executive-summary.md](executive-summary.md) | one page, for landing pages and evaluations |
| [blog-draft.md](blog-draft.md) | public post (draft) |
| [results.md](results.md) | hypotheses, findings, product findings F1–F5, comparison |
| [cluster-1-report.md](cluster-1-report.md), [cluster-2-report.md](cluster-2-report.md) | per-cluster results and deviations |
| [post-study-integrity.md](post-study-integrity.md) | production unchanged, cleanup verified |
| [limitations.md](limitations.md) | threats to validity and limitations |
| [architecture-audit.md](architecture-audit.md) | Phase 0 source audit (+ corrections) |
| [methodology.md](methodology.md), [test-cases.md](test-cases.md) | pre-registered design, deviations |
| [experimental-architecture.md](experimental-architecture.md), [diagrams/](diagrams/README.md) | topology, ownership, boundaries, five figures |
| [environment-inventory.md](environment-inventory.md), [upgrade-assessment.md](upgrade-assessment.md), [backup-and-rollback.md](backup-and-rollback.md) | Phase 1 |
| [reproducibility.md](reproducibility.md), [harness/](harness/) | how to rerun it |
| [evidence/](evidence/) | sanitized raw records per cluster |

## Execution log (append-only)

- 2026-12-06 Gate 1 approved by owner; vcluster topology accepted (disposable,
  outside GitOps). Cluster 2 rename migration done as a separate prep change.
- 2026-12-06 Cluster 1: chart 0.12.10 → 0.12.13 via the existing Argo app.
  Verified: Argo Synced/Healthy, 21/21 GitSecrets `Synced`, all 22 managed
  Secret data hashes identical to the pre-upgrade backup, 0 errors in
  controller logs, webhook admits a server-side dry-run of an existing object.
- 2026-12-06 Cluster 2: Keyfold 0.12.13 installed via a new Argo app (same
  key Secret, same namespace, webhook off); old app removed (no finalizer →
  resources orphaned, CRD kept); orphaned old Deployment/RBAC deleted by hand.
  Controller reports v0.12.13, identity loaded from the unchanged key Secret.
- 2026-12-06 Cluster 2: the owning application's chart re-applies the GitSecret under
  `keyfold.opscalehub.io`. Controller logged "adopting target Secret from
  pre-rename GitSecret"; target Secret data hash identical to backup
  (digest recorded privately), sole owner now the new object, no Secret owned by the old
  group. Old CRD deletion left to the owner (irreversible step).
- 2026-12-06 Unrelated pre-existing incident on Cluster 2 (egress proxy image
  pull 403) fixed before the study; recorded so it is not mistaken for a
  study effect.
- 2026-12-06 Cluster 2: owner deleted the old CRD; target Secret hash
  re-checked after deletion: unchanged. Egress proxy restored (public digest-
  pinned mirror); in-cluster CONNECT to an external API host established.
  Both clusters at v0.12.13 and healthy: Gate 2 complete.
- 2026-12-06 Gate 3: Cluster 1 run c1-202612061735 (17:35–18:00 UTC), Cluster 2
  run c2-202612061802 (18:02–18:39 UTC). All hypotheses PASS in both; see
  reports for deviations. Gate 4: both torn down, production unchanged,
  evidence sanitized.
