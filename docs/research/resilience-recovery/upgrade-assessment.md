# Upgrade assessment

Target: **v0.12.13** (latest GitHub release, 2026-12-06). Both clusters run
Kubernetes 1.36.2; no compatibility concern found in UPGRADING.md.

## Cluster 1: v0.12.10 → v0.12.13 (patch, upgrade first)

- Method: bump `targetRevision` 0.12.10 → 0.12.13 in the existing Argo
  Application (one-line GitOps change; same mechanism, same values).
- Release notes reviewed: 0.12.11 (multi-replica webhook, Artifact Hub
  metadata), 0.12.12 (docs/site), 0.12.13 (arm64 cross-compile, docs). No
  breaking change; no values change needed at `replicaCount: 1`.
- Risk: low. Webhook CA now persists (0.12.10 already), so a restart does not
  block GitSecret writes.
- Health check: Argo Synced/Healthy, pod Ready, all 21 GitSecrets `Synced`,
  no new `UnsealFailed`, webhook admits a dry-run apply of an existing object.

## Cluster 2: git-secret v0.7.1 → Keyfold v0.12.13 (rename migration)

This is **not a version bump**: new chart, new image, new CRD API group. The
documented path (UPGRADING.md "Upgrading from v0.10.x") requires:

1. Rewriting the one GitSecret manifest's `apiVersion` (`keyfold migrate`) in
   the **application repo that owns it** (its Argo tracking id names the owning application).
2. Replacing the `git-secret-controller` Argo Application with a `keyfold` one
   (same controller key Secret).
3. Letting the new controller adopt the existing target Secret (supported:
   `ownedByLegacyNamesake`), then deleting the old CRD.

Conflicts with study constraints — **needs explicit owner decision**:

- It changes production GitOps manifests in two repositories and swaps the
  controller deployment. That is exactly what the study otherwise forbids;
  it is justified only because "latest release" is impossible otherwise.
- Between steps 2 and 4 nothing reconciles (existing Secret keeps serving).
- The object has no `spec.recipients`; fine for v0.12.13 (webhook off), but it
  must be re-sealed before ever enabling verified recipients.
- Controller A's **identity (key) is preserved**; the controller *software* is
  replaced. The report will say so.

Options: (a) do the migration as a separate, documented change before the
study; (b) leave Cluster 2 on v0.7.1 and mark its study `BLOCKED` for
"latest release" while still running the vcluster experiment there with
v0.12.13 (B is independent of A's version). Recommendation: **(a)**, done as
its own change with its own rollback, not as part of the experiment.
