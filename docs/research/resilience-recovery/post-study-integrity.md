# Post-study integrity

| Check | Cluster 1 | Cluster 2 |
|---|---|---|
| Production objects hashed (GitSecret specs, managed Secret data, controller Deployment, controller key Secret) | 45 | 4 |
| Changed during the study (8 comparisons each, incl. after teardown) | **0** | **0** |
| Controller A image / identity | v0.12.13, key Secret unchanged | v0.12.13, key Secret unchanged |
| GitSecrets Ready after | 21/21 | 1/1 |
| Argo CD after | 33/33 Synced, Healthy | 19 Healthy; `root` OutOfSync as before the study |
| Study namespace | deleted (label checked first) | deleted (label checked first) |
| Cluster-scoped leftovers (roles, bindings, webhooks, PVs by claim namespace) | none | none |
| Test keys and kubeconfigs on the workstation | removed | removed |
| Plaintext marker in any retained file | none | none |

**Explicit statement.** No production resource, GitOps configuration,
controller identity or existing Secret was changed by the experiment in either
cluster. The upgrades that preceded the experiment (Cluster 1: chart 0.12.10 →
0.12.13; Cluster 2: git-secret v0.7.1 → Keyfold v0.12.13) were separate,
approved changes, recorded in [README.md](README.md); in both, Secret data
hashes were identical before and after.
