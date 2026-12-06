# Results

Per-cluster detail: [cluster-1-report.md](cluster-1-report.md),
[cluster-2-report.md](cluster-2-report.md). Each cluster is assessed on its
own evidence; neither result is used to support the other.

## Hypotheses

| Hypothesis | Cluster 1 | Cluster 2 |
|---|---|---|
| H1 Independent recovery: B, holding only its own key, recovers data first sealed to A′, after a supported rewrap, byte-identical | **PASS** (7/7 cases, every value) | **PASS** (7/7) |
| H2 Persistence: after restart and after uninstall + reinstall with the retained key | **PASS** | **PASS** |
| H3 Retirement: after removing A′ and destroying its key, B′ still recovers; payload unchanged by add/remove | **PASS** | **PASS** |
| H4 Fail-closed: bad key, bad ciphertext, wrong recipient, moved object | **PASS** (no partial Secret in any case; recovery after correction) | **PASS** |

Production integrity: no production GitSecret, keyfold-managed Secret,
controller Deployment or controller key changed during or after either
experiment (8 comparisons per cluster).

## What the evidence shows

1. **Recovery needs one recipient key, not the original controller.** B never
   held A′'s or A's key (only B's key was put into its Secret; fingerprint
   checked at start). It produced Secrets whose every value hashed equal to the
   value before sealing, across binary, empty, Unicode, multi-key, 4-recipient
   and ~512 KiB data.
2. **Rewrap touches only the wrapped key.** In 20 rewraps (10 per cluster) and
   both retirement sequences, `encryptedData` was byte-identical before and
   after; only `encryptedKey` changed.
3. **Removal is not revocation.** A removed key still decrypts copies made
   before the removal (shown in both clusters with fresh keys). After `rekey`
   the payload changes. This matches ADR-0004.
4. **Availability and recoverability are separate.** With B crash-looping or
   unable to start, existing Secrets kept serving; with B gone and every
   Secret deleted, a reinstalled B rebuilt them from ciphertext alone.

## Product findings (for Keyfold, separate from the study's claims)

| # | Finding | Severity | Suggested change |
|---|---|---|---|
| F1 | Leader-election lease name is fixed, so two releases **in one namespace** share it; the second stands by while reporting Ready. | By design | None. The supported model is one controller per cluster; running two side by side is outside it. Worth one line in the chart README. |
| F2 | No `LeaderElectionReleaseOnCancel`: a restarted controller waits ~15 s for the old lease. | Low | Set it (safe: the process exits after cancel). |
| F3 | GitSecrets over ~256 KiB cannot use client-side `kubectl apply`. | Low (docs) | Document server-side apply (`--server-side`, Argo CD `ServerSideApply=true`). |
| F4 | `keyfold unseal` treats `/dev/null` as a terminal and refuses. | Low | Check for a TTY, not a character device. |
| F5 | The controller reads its key only at start; replacing the key Secret needs a restart. | Info | Document, or add a checksum annotation in the chart. |

None of these affects confidentiality or the recovery result. F1 needs no
change; F2–F5 are candidates for small follow-ups, not made in this study.

## Comparison of the two environments

| | Cluster 1 | Cluster 2 |
|---|---|---|
| Time to Ready per object | 0.36–0.98 s | 2.6–12.5 s |
| Restart → Secret recreated | 18.5 s | 13.2 s |
| Reinstall → all recreated | 23.2 s | 55.2 s |
| Topology deviations | none | emptyDir; CoreDNS image |
| Harness defects hit | 4 (fixed during the run) | 3 (all in T8 re-run logic; fixed) |

The timing difference is not explained by this study (see limitations).
