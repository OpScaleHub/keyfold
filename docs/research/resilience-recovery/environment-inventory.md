# Environment inventory (Phase 1)

Captured 2026-12-06, read-only (`kubectl get`). Identifiers anonymized for
publication; the mapping to real clusters is kept outside the repository.

| | Cluster 1 | Cluster 2 |
|---|---|---|
| Distribution / Kubernetes | k0s, v1.36.2 | k0s, v1.36.2 |
| Nodes / namespaces | 2 / 49 | 3 / 21 |
| Product generation | **Keyfold** | **pre-rename git-secret** |
| Controller image | `keyfold-controller:v0.12.10` | `git-secret-controller:v0.7.1` |
| Helm chart | `keyfold` 0.12.10 (OCI) | `git-secret-controller` 0.7.1 (OCI) |
| CRD | `gitsecrets.keyfold.opscalehub.io` v1alpha1 | `gitsecrets.git-secret.opscalehub.io` v1alpha1 |
| Install mechanism | Argo CD Application, multi-source (chart + keyring from Git), automated prune + selfHeal, SSA | Argo CD Application, chart only, automated prune + selfHeal, SSA |
| Argo status | Synced / Healthy | Synced / Healthy |
| Watch scope | cluster-wide | cluster-wide |
| Leader election | on | on |
| Admission webhook | **on**: verified recipients (keyring ConfigMap), default required role `recovery`, `failurePolicy: Fail`, all namespaces | off |
| GitSecrets | 21 in 9 namespaces, all `Synced` | 1 (one application namespace), `Synced`, **no `spec.recipients`** (sealed before v0.8) |
| Notable baseline | — | Argo `root` app already `OutOfSync` (pre-existing, unrelated) |

Not collected: Secret values, key material, kubeconfigs, tokens.

Baseline checksums of production objects (to prove "unchanged" afterwards) are
taken at the start of Gate 2 as hashes of `spec` (GitSecrets) and of
`metadata.resourceVersion`+data hash (target Secrets), stored locally only.
