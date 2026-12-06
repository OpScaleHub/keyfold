# Backup and rollback

Before any mutation in a cluster (stored locally, never committed):

1. `kubectl get gitsecrets -A -o yaml` (+ the CRD) — ciphertext only.
2. Hashes of every target Secret's `data` (not the data).
3. The Argo Application spec(s) and the Git commit they point at.
4. Confirm an off-cluster copy of the controller key exists (operator
   attests; we do not read it).

## Cluster 1 rollback
Revert the `targetRevision` commit; Argo re-syncs 0.12.10. CRD is unchanged
between these versions.

## Cluster 2 rollback (rename migration)
Until the old CRD is deleted, rollback is: revert both Git changes, Argo
re-creates `git-secret-controller` 0.7.1, which still owns its old object; the
target Secret is re-adopted by owner reference. **Do not delete the old CRD
until the new object has been `Synced` for a full verification pass.**

## Experiment rollback (both)
Delete the test host namespace (vcluster) after recording evidence; verify no
cluster-scoped leftovers (`ClusterRole*`, VWC, CRD, PVs) carry the study label.
