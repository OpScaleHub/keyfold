# Test cases

Defined before execution (see [methodology.md](methodology.md)); implemented in
[harness/kfstudy.sh](harness/kfstudy.sh). Every value carries a run-unique
marker (`KFCANARY-<run>`) so logs and evidence can be scanned for plaintext
without knowing the values.

## Synthetic data

| Case | Keys | Content | Recipients at seal | Purpose |
|---|---|---|---|---|
| tc01-single | 1 | marker + 32 hex | A′, R | baseline |
| tc02-multi | 5 | marker + base64 per key, names incl. `ca.crt`, `config.json` | A′, R | multi-key |
| tc03-binary | 1 | 4096 random bytes + NUL/0xFF bytes | A′, R | binary safety |
| tc04-large | 1 | ~512 KiB | A′, R | size |
| tc05-unicode | 1 | Persian, CJK, emoji, quotes, `$HOME`, backticks, `\n`, `\t`, CRLF | A′, R | encoding |
| tc06-empty | 2 | one empty value, one normal | A′, R | edge case |
| tc07-four-recipients | 1 | marker + hex | A′, B′, R (+B) | many recipients |
| tc08-retire | 1 | marker + hex (generated inside Test 8) | A″, R | retirement |
| fx-corrupt / fx-missing-recipient | 1 | marker + hex | A′, R | failure fixtures |

A′ = original (disposable) controller identity; B = test controller; B′, A″, B″
= further disposable identities; R = disposable test recovery key. All are
generated per run, per cluster, and destroyed at teardown.

## Checks

| Test | Check | Pass criterion |
|---|---|---|
| T1 Baseline | Controller A ready; GitSecrets Ready; Argo state; SHA-256 of every production GitSecret spec, keyfold-managed Secret data, controller Deployment and controller key Secret | recorded; no study namespace exists |
| T2 Provision B | B's loaded fingerprint == B; B cannot list Secrets cluster-wide; host has no study GitSecrets | all true |
| T3 Rewrap | `recipients add B` | `encryptedData` digest identical before/after; recipient count +1 |
| T4 Recovery | apply rewrapped objects; wait Ready; compare SHA-256 of every recovered value; scan B logs for the marker | all digests equal; 0 marker hits |
| T5 Restart | restart B; delete one target Secret; B recreates it | new pod UID; all digests equal |
| T6 Reinstall | uninstall B, delete every target Secret, reinstall B with the retained key Secret | all Secrets recreated; digests equal |
| T7 Failures | corrupted ciphertext; object not wrapped to B; invalid `spec.recipients`; renamed object; invalid key; missing key (rolling and cold start); interrupted reconcile | fail closed (no Secret, `Ready=False`); recovers after correction |
| T8 Retirement | add B″, remove A″, destroy A″, rekey | payload unchanged through add/remove; B″ recovers before and after A″ is destroyed; A″ cannot open the new wrap |
| Integrity | production digests after every test and after teardown | identical to T1 |

Result categories: PASS, FAIL, OBSERVED (behaviour recorded, no pass
criterion), BLOCKED, NOT TESTED, NOT APPLICABLE.
