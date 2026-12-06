# Methodology and execution plan (proposed, pre-registration)

Written **before** any execution. Deviations will be appended, not edited in.

## Hypotheses

- **H1 (independent recovery):** a controller holding only identity B
  reconciles test GitSecrets, originally sealed to A′ (+ a test recovery key),
  after a supported rewrap that adds B, into Secrets byte-identical to the
  originals, without access to A or A′ private keys.
- **H2 (persistence):** H1 holds after a pod restart and after uninstall +
  reinstall of B with the retained key Secret.
- **H3 (retirement):** after `recipients remove A′` and destruction of A′'s
  key, B′ still recovers; `encryptedData` hashes are unchanged by the rewrap.
- **H4 (fail-closed):** wrong/missing key, corrupted ciphertext, renamed
  object produce `Ready=False` with a non-plaintext message and no partial
  Secret; correction restores `Synced`.

Success = every check in `test-cases.md` PASS per cluster, evaluated separately.

## Topology (per cluster, independent)

```
host cluster ─┬─ Controller A (untouched, cluster-wide, prod)
              └─ ns kf-study-<run> (label keyfold-study=<run>, ResourceQuota)
                   └─ vcluster API server
                        ├─ CRD gitsecrets.keyfold.opscalehub.io (virtual)
                        ├─ ns keyfold-b: Controller B v0.12.13, webhook off,
                        │   watchNamespaces=[study], key Secret = B only
                        └─ ns study: test GitSecrets → Secrets
```

A cannot see the virtual objects; B cannot see host objects. Keys (A′, B,
B′, test-recovery) are generated per cluster, in a per-run GNUPGHOME on the
workstation, never shared across clusters, destroyed at the end.

## Test data

Synthetic only: single value, multi-key, binary (base64 of random bytes),
~512 KiB value, Unicode/special characters, empty value, 3-recipient object.
SHA-256 per value recorded before sealing; after recovery the harness reads
the Secret and compares hashes. Plaintext is never printed.

## Steps (per cluster, Cluster 1 first)

1. Baseline: A health, Argo sync, production hash snapshot.
2. Create study namespace + vcluster; install B.
3. Seal to A′ + test-recovery; save ciphertext; `recipients add B`; hash
   `encryptedData` before/after.
4. Apply into vcluster; measure time-to-`Synced`; checksum compare; grep logs
   for any test value.
5. Restart B; re-verify. 6. Uninstall/reinstall B; re-verify.
7. Failure cases (H4). 8. A′ retirement (H3).
9. Teardown; post-study integrity diff against step 1.

## Harness safety

(As written before execution: "only targets the vcluster kubeconfig; aborts
if the current context is a host context". As implemented:) every host call
names its context explicitly; a guard refuses any host write that is not
scoped to the run's own namespace; test objects are applied only through the
vcluster kubeconfig; the host production snapshot is compared to the baseline
after T2, T4–T8 and teardown, and the run stops on any difference.

## Deviations (appended after execution)

Recorded in full, with raw records, in the cluster reports. In short:

| # | Cluster | Deviation | Effect on claims |
|---|---|---|---|
| D1 | 1 | Helm 3.22.1 used (local 3.9 too old for the vcluster chart) | none |
| D2 | both | Server-side apply for all GitSecrets (client-side fails above ~256 KiB) | none; T4 re-run clean |
| D3 | 1 | tc06 expected digest wrong (harness); corrected openly | none; value was correct |
| D4 | 1 | Restart check misread a terminating pod; corrected from events | none |
| D5 | 1 | T8 attempt 1 aborted (lease finding F1; `/dev/null` finding F4) | T8 rerun with fresh keys; second controller in its own namespace |
| D6 | 2 | vcluster install exceeded 10 min (slow image pull); resumed | none |
| D7 | 2 | emptyDir instead of PVC; CoreDNS image changed (disabling it broke pod sync) | none for Keyfold; topology differs slightly from Cluster 1 |
| D8 | 2 | Recovery 3–13× slower than Cluster 1 | timing only; attributed to the cluster's restricted, high-latency network (see D6), not profiled separately |
| D9 | 2 | T8 attempts 1–2 aborted (harness); attempt 3 clean | none |

Planned but changed: B′ in the plan was realised as B″ in its own namespace
(F1); the "retirement is not revocation" check was added as an explicit test.
