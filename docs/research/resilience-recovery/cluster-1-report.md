# Cluster 1 report

Run `c1-202612061735`, 2026-12-06 17:35–18:00 UTC. Raw records:
[evidence/cluster-1/evidence.jsonl](evidence/cluster-1/evidence.jsonl) (119 lines).

## Environment
k0s, Kubernetes v1.36.2, 2 nodes (amd64). Keyfold v0.12.13 (chart 0.12.13),
upgraded from 0.12.10 the same day via its existing Argo CD Application.
Controller A: cluster-wide watch, admission webhook with verified recipients.
Test topology: vcluster 0.38.0 (`vcluster-oss`, Apache-2.0), default
settings (embedded SQLite on a PVC, StorageClass reclaim `Delete`).
Sealing CLI: `keyfold` built from tag v0.12.13. GnuPG 2.4.8.

## Results

| Test | Result | Evidence |
|---|---|---|
| T1 Baseline | PASS | A ready on v0.12.13; 21/21 GitSecrets Ready; 33/33 Argo apps Synced+Healthy; 45 production objects hashed |
| T2 Provision B | PASS | fingerprint matched; cluster-wide Secret list: **no**; in scope: yes; 0 study GitSecrets on host |
| T3 Rewrap | PASS | 10/10 objects: `encryptedData` digest unchanged, recipients 2→3 (3→4 for tc07) |
| T4 Independent recovery | PASS | 7/7 cases Ready in 0.36–0.98 s; every value's SHA-256 equal; 0 marker hits in logs |
| T5 Restart | PASS (corrected) | digests equal; deleted Secret recreated 18.5 s after restart; see deviation D4 |
| T6 Reinstall | PASS | all 7 Secrets rebuilt from ciphertext in 23.2 s after reinstall; digests equal |
| T7 Failures | PASS (fail-closed) | see table below |
| T8 Retirement | PASS (attempt 2) + offline check | payload digest identical in states 0/1/2; B″ recovers before/after A″ destroyed and after rekey |
| Integrity | PASS | 8 comparisons, 45/45 objects unchanged each time, incl. after teardown |

Value comparisons: 63, of which 62 matched at first comparison; the one
mismatch was a harness defect (D3), re-verified as a match.

### Test 7

| Condition | Observed | Result |
|---|---|---|
| corrupted ciphertext | `UnsealFailed`: AEAD authentication failed; no Secret | PASS; correct object → Synced, digest equal |
| object not wrapped to B | `UnsealFailed`: "No secret key"; no Secret | PASS; `recipients add B` → Synced |
| invalid `spec.recipients` | rejected by the API server (CRD pattern) | PASS |
| renamed object (same ciphertext) | `UnsealFailed`: AEAD authentication failed | PASS (AAD binding) |
| invalid key, rolling restart | new pod CrashLoopBackOff, old pod keeps serving | OBSERVED |
| missing key, rolling restart | new pod ContainerCreating, old pod keeps serving | OBSERVED |
| invalid key, cold start | exits at "import GPG private key"; CrashLoopBackOff; 7/7 Secrets still served | OBSERVED |
| missing key, cold start | `FailedMount`; pod Pending | OBSERVED |
| key restored | deleted target recreated, digest equal | PASS |
| interrupted reconcile (Secrets deleted, B killed) | all 7 recreated, digests equal | PASS |

## Deviations (as they happened)
- D1 Helm v3.9 could not render the vcluster chart; v3.22.1 (checksum-verified) used.
- D2 tc04 (711 KB manifest) exceeds the 256 KiB annotation limit of
  client-side apply; all applies switched to server-side; T4 re-run from a clean state.
- D3 Harness took tc06's expected digest through `yq`, which read the empty
  value as `null`; corrected in the open (`expected.original.jsonl` kept), harness fixed.
- D4 Harness compared pod UIDs while the old pod was terminating; events show
  the restart (new pod started 17:49:25Z, old killed 17:49:36Z); harness fixed.
- D5 T8 attempt 1: second controller in the same namespace never became
  leader (finding F1); A′ check wrote to `/dev/null`, which the CLI refuses
  (finding F4). Attempt 2 with fresh A″/B″ and B″ in its own namespace; the
  A-vs-old-ciphertext check repeated offline with a third fresh pair.
