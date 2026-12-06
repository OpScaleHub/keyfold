# Cluster 2 report

Run `c2-202612061802`, 2026-12-06 18:02–18:39 UTC. Raw records:
[evidence/cluster-2/evidence.jsonl](evidence/cluster-2/evidence.jsonl) (116 lines).
Independent of Cluster 1: new keys, new data, separate run.

## Environment
k0s, Kubernetes v1.36.2, 3 nodes (amd64). Network with restricted access to
some public registries (Docker Hub and registry.k8s.io answer HTTP 403).
Keyfold v0.12.13, migrated the same day from the pre-rename git-secret
v0.7.1 (same controller key; see [upgrade-assessment.md](upgrade-assessment.md)).
Controller A: cluster-wide watch, no admission webhook.
Test topology: vcluster 0.38.0 with two settings changed
([harness/values/cluster-2-vcluster.yaml](harness/values/cluster-2-vcluster.yaml)):
emptyDir instead of a PVC (the default StorageClass retains volumes), and
CoreDNS from registry.k8s.io (the default image is on Docker Hub).

## Results

| Test | Result | Evidence |
|---|---|---|
| T1 Baseline | PASS | A ready on v0.12.13; 1/1 GitSecret Ready; 19 Argo apps, 18 Synced (pre-existing `root` OutOfSync), 19 Healthy; 4 production objects hashed |
| T2 Provision B | PASS | as Cluster 1 |
| T3 Rewrap | PASS | 10/10 objects, payload digest unchanged |
| T4 Independent recovery | PASS | 7/7 cases Ready in 2.6–12.5 s; all digests equal; 0 marker hits |
| T5 Restart | PASS | distinct pod UIDs; deleted Secret recreated 13.2 s after restart |
| T6 Reinstall | PASS | all 7 rebuilt in 55.2 s after reinstall started (includes image pull and lease wait) |
| T7 Failures | PASS (fail-closed) | same outcomes as Cluster 1 for every condition |
| T8 Retirement | PASS (attempt 3) | payload unchanged through add/remove; A″ opens the original copy, cannot open the retired wrap; B″ recovers before/after A″ destroyed and after rekey |
| Integrity | PASS | 8 comparisons, 4/4 unchanged, incl. after teardown |

Value comparisons: 56, 55 matched; the mismatch is in aborted T8 attempt 1 (D9).

## Deviations
- D6 vcluster install exceeded Helm's 10 min wait: the 160 MB control-plane
  image took 9 m 36 s to pull. Phase resumed with the same run.
- D7 First Cluster 2 values disabled CoreDNS; the vcluster syncer then refuses
  to create pods ("waiting for DNS service IP"). Corrected to the
  registry.k8s.io image. That pull also returned 403 on the node (the
  cluster's registry mirror is not active on that node); the syncer only
  needs the DNS Service IP, so testing proceeded without a running CoreDNS.
- D8 Recovery times are 3–13× Cluster 1's. Not investigated; reported as measured.
- D9 T8 attempt 1: two expected digests for tc08 (harness); attempt 2: the
  re-run kept the previous B″ pod, which had loaded the previous key at
  start (observation F5), and strict mode aborted on an expected failure.
  Both fixed; attempt 3 clean.
