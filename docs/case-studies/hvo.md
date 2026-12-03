# Case study: Keyfold at HVO

> **Maintainer-operated usage.** HVO is run by Keyfold's maintainer. This is
> real usage, but it is not independent adoption, and it should be weighed
> accordingly. All figures are as of 3 December 2026 and come from the live
> cluster, the GitOps repository history, and two drills run that day.

## The platform

HVO is a self-hosted internal developer platform on Kubernetes. A team
connects a Git repository, and HVO builds it with buildpacks and runs it in a
tenant-isolated environment. HVO also provides previews, observability, and a
portal, CLI and MCP interface for developers and AI agents.

## The problem

Before Keyfold, HVO used git-secret-controller, Keyfold's predecessor from the
same team. Most platform secrets, though, never went through Git. Hand-run
bootstrap scripts created them from a local, gitignored env file. So Git could
not rebuild the cluster on its own: a rebuild needed that one file on one
laptop. No single incident caused the change; the risk was structural.

## Deployment

| | |
|---|---|
| Clusters | 1: k0s, Kubernetes 1.36. It is the pre-production cluster of a platform that also runs tenant workloads |
| GitOps | Argo CD with automated sync. Keyfold itself is an Argo CD Application installed from the OCI Helm chart |
| Objects | 16 `GitSecret`s in 8 namespaces: identity provider, certificate management, object storage, backups, cluster access, the HVO control plane, and tenant applications |
| Versions | Started on v0.10.0 in November 2026, then v0.11.0, now v0.12.1 |
| Controller footprint | 32 MiB memory requested |

Parts in use:
- the controller and admission webhook. The webhook rejects `GitSecret`s whose
  recipients don't match their keys;
- the `keyfold` CLI, with a shared [keyring file](../architecture/keyring.md)
  that defines roles;
- the git hooks (pre-commit, pre-push, `verify`) on the GitOps repository,
  guarding a `secrets/` folder of sealing inputs, since December 2026.

Not in use: `kubectl keyfold` and the sealing console.

**Recipients.** Every `GitSecret` is sealed to three recipients:
- the cluster's controller;
- one person;
- an offline recovery key, whose private half is kept off the cluster and off
  the workstation.

The repository key for the git hooks is wrapped only to the person and the
recovery key, not to the controller. One person seals and rewraps, helped by
AI coding agents that run the CLI on that person's workstation.

HVO also builds on Keyfold in its product. Its `hvo seal` command lets tenants
commit encrypted application secrets as `GitSecret`s, so tenant apps get the
same Git-only secret flow as the platform.

## Evidence

No real incident has happened yet. The behaviour below comes from drills run
on 3 December 2026 against the live cluster, using a throwaway secret in a
scratch namespace.

**Recovery drill**

1. A canary secret was sealed to the production keyring and applied. The
   controller produced the `Secret` within seconds.
2. **Losing the cluster.** The value was recovered offline from the manifest
   with `keyfold unseal` and one person's key, with no cluster access.
3. **Losing the controller key.**
   - A replacement controller identity was generated.
   - `keyfold recipients add` added it and `recipients remove` removed the old
     one. The rewrap took under a second.
   - Values were not re-encrypted, and the new key alone could unseal them.
4. **Fail-closed check.** The rewrapped object was applied to the cluster,
   which still ran the old controller. It failed closed: `Ready=False`, reason
   `UnsealFailed` ("No secret key"). Nothing leaked and nothing was partially
   applied.

Not exercised: unwrapping with the offline recovery key itself, which stays
offline by design.

**Git hooks drill**
- A plaintext file staged under `secrets/` reached history as ciphertext only,
  while the working copy stayed readable.
- A plaintext file committed with `--no-verify` was refused by `pre-push`,
  which named the file and the commit. `git keyfold verify` exited 3.

The hooks are too new to have caught a real accidental leak yet.

**Upgrades.** 0.10.0 → 0.11.0 → 0.12.1 were each a one-line chart version
bump in Git, applied by Argo CD, which also updated the CRD.
- Before 0.12, the [UPGRADING](../../UPGRADING.md) breaking-change list was
  checked: every recipient was already a full fingerprint, and no secret
  targeted service-account tokens.
- Nothing needed re-sealing, and every `GitSecret` reconciled Ready afterwards.

Keyfold caused no outages and no bugs the team noticed.

## What worked

- Secrets are ordinary, reviewable files in the GitOps repository, and Argo CD
  deploys them like everything else. The separate manual secret step is gone.
- The repository plus any one recipient key is enough to recover every value,
  as the drill showed.
- Nothing extra to host. Upgrades were uneventful, and failure modes behaved
  as documented, including failing closed.

## Limitations and open gaps

- **Sealing inputs still need a home.** The plaintext you seal from has to
  live somewhere. HVO's bootstrap env file is still local and gitignored.
- **Two recipient lists.** `GitSecret` recipients and the git plugin's
  repository key are separate encryption systems, with recipient lists that
  must be kept in sync by hand.
- **Adding a recipient needs every existing recipient's public key**,
  including the offline one. Passing `--keyring` with the shared keyring file
  solved this, and the error message said so.
- **Rough edges:**
  - the hooks need `git-keyfold` on each machine's `PATH`;
  - `keyfold help` prints an argument error instead of usage.
- **Scale.** This is one cluster, one operator and 16 objects. It says nothing
  about large teams, many clusters, or real recipient offboarding, which has
  only been drilled, not done.

## Follow-ups filed

These came directly from this adoption and are tracked as issues:
- `keyfold help` and `keyfold -h` should print usage (#175);
- a clear error from the hooks when `git-keyfold` is missing (#176);
- a `git keyfold verify` CI check, so plaintext is blocked server-side even
  without local hooks (#177): now the [keyfold verify action](../guides/ci-verify.md);
- one recipient list shared by `GitSecret`s and the git plugin (#178):
  proposed in [ADR 0008](../adr/0008-shared-recipient-list.md);
- a documented, scripted recovery-key drill (#179): now
  [`examples/drills/recovery.sh`](../../examples/drills/recovery.sh), see
  [disaster recovery](../security/disaster-recovery.md#drills-prove-it-on-a-schedule);
- hooks failing on branches without `.keyfold.yml` (#185): fixed in v0.12.3.
