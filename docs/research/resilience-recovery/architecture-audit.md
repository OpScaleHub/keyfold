# Architecture audit (Phase 0)

Status: **Gate 1 draft**, 2026-12-06. Source inspected at `main` = `236b4d9`
(latest release tag `v0.12.13`). Read-only; no code changed.

## Summary

| # | Question | Answer | Evidence |
|---|---|---|---|
| 1 | Can multiple controllers coexist in one cluster? | **Only if their watch scopes are disjoint.** Nothing in the reconciler checks *which* controller a GitSecret is meant for. | `internal/controller/gitsecret_controller.go` `SetupWithManager` (`For(&GitSecret{})`, no predicate); `Reconcile` L67–215 |
| 2 | Independent private-key Secret per controller? | Yes. Each pod imports its own key from `--gpg-private-key-file` into a private GNUPGHOME. | `cmd/keyfold-controller/main.go` L65, L88, L102–112; chart `gpgPrivateKey.existingSecret` |
| 3 | Independent watch scopes? | Yes: `--watch-namespaces` / chart `watchNamespaces` confines cache and RBAC (Role per namespace instead of ClusterRole). | `main.go` L64, L180–186; `charts/keyfold/templates/rbac.yaml` L2, L78–113 |
| 4 | Can B reconcile only selected test resources? | Only at **namespace** granularity. No label/annotation/recipient selector exists. | as 1, 3 |
| 5 | Shared resources that can conflict? | CRD (cluster-scoped, shared, harmless if same version). Leader-election Lease name is hard-coded but lives in the pod namespace, so separate namespaces → separate leases. VWC name = release fullname (distinct per release), but **any** enabled webhook applies cluster-wide (`namespaceSelector: {}`). `.status` of a GitSecret is written by every controller that watches it. | `main.go` L170–171; `rbac.yaml` L185–200; `templates/webhook.yaml` L21–40 |
| 6 | Can B decrypt without A's key? | Yes, if `encryptedKey` is wrapped to B. Decryption uses whatever secret key the local GNUPGHOME holds; no reference to A. | `internal/sealer/sealer.go` `Unseal` |
| 7 | Rewrap operations | `keyfold recipients add/remove FPR -f FILE --write` (calls `sealer.Rewrap`); `keyfold rekey` (keyring-driven recipient set). Requires the operator to hold a key that can **currently** open the blob. | `cmd/keyfold/recipients.go` L25–27; `cmd/keyfold/rekey.go` L18; `sealer.go` `Rewrap` |
| 8 | Removing a recipient | Content key is re-wrapped to the remaining set; `encryptedData` untouched. Removing the last `recovery` role needs `--force`. | `sealer.go` `Rewrap`; `docs/security/recipient-lifecycle.md` |
| 9 | Re-encrypt payload on removal? | **No** — only `encryptedKey` changes. Consequence: the removed key holder who saw the old content key can still decrypt *old and new* copies of the payload until a re-seal (new content key). Retirement ≠ revocation. | `sealer.go` `Rewrap` doc comment; recipient-lifecycle "Historical exposure" column |
| 10 | Interrupted rewrap/reconcile failure modes | Rewrap is an offline, whole-file text rewrite (atomic per object at apply time). Reconcile writes the target Secret in one apply; decrypt failure sets `Ready=False/UnsealFailed` and **does not requeue** (waits for spec/key change). AEAD binds `namespace/name/key`, so a copied/renamed entry fails closed. | `gitsecret_controller.go` L115–129; `sealer.go` `aad` |
| 11 | Partial-failure detection | Conditions (`Synced`, `UnsealFailed`, `TargetConflict`, `ApplyFailed`, …) + `status.recipients`/`recipientCount`; `VerifyRecipients` logs blob/spec drift (non-fatal). | `gitsecret_controller.go` L104–113, L278–285 |
| 12 | Security of two identities | Each identity is a full decryption capability for every object wrapped to it. B's key must be treated as production-grade while it exists, then destroyed; B's RBAC must be namespaced. | threat-model T3/T4 |

## Critical finding: overlapping controllers fight over `.status`

A controller that watches a namespace reconciles **every** GitSecret there.
If Controller A (cluster-wide in both clusters, see inventory) sees a test
GitSecret wrapped only to B, it will: fail to unseal → set
`Ready=False/UnsealFailed`. B sets `Ready=True/Synced`. Each status write is a
watch event for the other, so the two controllers alternate status writes
(bounded only by `persistStatus`'s change detection, which always sees a
change). A does **not** delete or modify the target Secret on unseal failure
(L118–129), so data is safe, but the result is an API write loop and
non-deterministic evidence.

**Conclusion: namespace separation is not sufficient while A is cluster-wide,
and narrowing A's scope is a production GitOps change, which the study
forbids.** The preferred topology ("B in a test namespace of the same API
server") is therefore **not safe** in either cluster as currently configured.

Additional blocker on Cluster 1 only: its admission webhook is enabled with
verified recipients and `failurePolicy: Fail` for all namespaces. Any GitSecret
whose keys are not in the GitOps-managed keyring (B's would not be) is rejected
at admission. Adding B to the keyring is again a production GitOps change.

## Recommended experimental topology

Run B inside a **virtual control plane** (vcluster) hosted in a dedicated
namespace of each cluster:

- GitSecrets and the CRD exist only in the virtual API server — Controller A
  and A's webhook never see them (different API server, different etcd/sqlite).
- B is installed with the unmodified upstream chart, `webhook.enabled=false`,
  its own key Secret, inside the vcluster.
- Pods are scheduled on the real nodes (so real kubelet, real networking,
  real restarts), contained in one host namespace with a ResourceQuota.
- Teardown = delete one host namespace (+ verify nothing cluster-scoped left).

Fallback if vcluster is not acceptable: a disposable kind/k3d cluster on the
operator workstation. That still proves the cryptographic claim but not
"in the real clusters", and must be reported as such.

Rejected alternatives: patching A's `watchNamespaces` (GitOps change);
adding a selector to the controller (code change made only to enable the test);
uninstalling A temporarily (disruption).

## Supported / unsupported scenarios

| Scenario | Status |
|---|---|
| B recovers data wrapped to it, no access to A's key | Supported (core design) |
| Rewrap to add B without re-sealing payload | Supported, needs a current recipient key to run |
| Retire A′ by rewrap + key destruction | Supported; payload unchanged (record ciphertext hash before/after) |
| Two controllers, overlapping scope | **Unsafe** (status loop) |
| Per-object controller selection | **Not supported** (namespace granularity only) — product observation, not a defect |
| B reinstall with retained identity | Supported (key lives in a Secret, not generated by the pod) |

## Corrections after execution (append-only)

- **Q5, leader election — incomplete.** Separate namespaces do get separate
  leases (confirmed). But the audit did not consider two releases in the
  **same** namespace: the Lease name is hard-coded
  (`cmd/keyfold-controller/main.go` L171, `keyfold-controller.keyfold.opscalehub.io`),
  so the second controller waits for the first's lease indefinitely while its
  pod reports **Ready**. Observed in Cluster 1, Test 8 attempt 1. Not a defect:
  the supported model is one controller per cluster. No change planned
  beyond a line in the chart README.
- **Restart handover.** `LeaderElectionReleaseOnCancel` is not set, so a
  restarted controller waits for the old lease to expire (~15 s) before
  reconciling. Existing Secrets keep serving; only reconciliation pauses.
- **Large objects.** A GitSecret above ~256 KiB cannot be applied with
  client-side `kubectl apply` (the `last-applied-configuration` annotation
  limit). Server-side apply works (both clusters' Argo CD apps already use
  it). Not documented today.
- **CLI.** `keyfold unseal` treats `/dev/null` as a terminal (character
  device) and refuses to print; pipe the output instead.
