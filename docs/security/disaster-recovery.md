# Disaster recovery

The reason this project exists: **the encrypted Git repository plus any one
authorized recipient private key is enough to recover every secret.** No
Kubernetes cluster, controller, or single key is a single point of catastrophic
failure.

This document is the operator runbook for each failure mode. Every scenario has a
matching test in [`internal/sealer/recovery_test.go`](../../internal/sealer/recovery_test.go)
— the guarantees are cryptographic, not operational, so they are proven without a
cluster.

See also: [architecture/overview.md](../architecture/overview.md) (the "loss vs
compromise" and "cluster is disposable" diagrams) and
[threat-model.md](threat-model.md) T1–T4.

## Prerequisites for recovery to be possible

These are not optional. Set them up on day one, not after an incident:

1. **Every production `GitSecret` is wrapped to at least one offline recovery
   recipient** — a GPG key held outside any cluster and outside any single
   operator's daily-use keyring (e.g. on a hardware token in a safe). This is
   invariant #1.
2. **The controller's private key is backed up** somewhere independent of the
   cluster it runs in (sealed backup, secret manager, offline media).
3. **The Git repository is mirrored** — the ciphertext is the durable artifact;
   if it only exists on one host, that host is a single point of failure (T-repo).
4. **`keyfold` and `gpg` are available** to whoever holds a recovery key —
   together with the **public keys of every recipient**, best as an
   environment [keyring file](../architecture/keyring.md) with embedded
   `publicKey`s committed next to the manifests. Rewrapping wraps to the whole
   recipient list, so each one's public key is needed, not just the new one's.

## Scenario table

| # | Failure | Recoverable? | Runbook |
|---|---|---|---|
| A | Controller pod / Deployment destroyed | Yes, automatic | [§A](#a--controller-destroyed) |
| B | Entire Kubernetes cluster lost | Yes | [§B](#b--whole-cluster-lost) |
| C | Controller private key lost (no backup) | Yes, if any other recipient survives | [§C](#c--controller-key-lost) |
| D | An operator leaves | Yes | [§D](#d--operator-leaves) |
| E | A recipient private key **compromised** | Partially — see the limit | [§E](#e--recipient-key-compromised) |
| F | `GitSecret` rolled back / rewritten in Git | Yes (re-apply correct revision) | [§F](#f--object-rolled-back-in-git) |
| G | Git repository itself lost | Only from a mirror / backup | [§G](#g--repository-lost) |
| H | No cluster at all — you need the values themselves | Yes, with any one recipient key | [§H](#h--read-the-values-without-a-cluster) |

---

## A — controller destroyed

**Nothing to do.** The `GitSecret` objects are in etcd (and Git); the target
`Secret`s are owned by them. Redeploy `keyfold-controller` with the same GPG
identity (same `GPG_PRIVATE_KEY_FILE` secret) and it reconciles everything back on
first pass.

If the target `Secret`s were also lost (etcd damage), the controller recreates
them from the `GitSecret`s — no data is only in the `Secret`.

## B — whole cluster lost

1. Stand up a new cluster.
2. Install the CRD (`config/crd/bases/keyfold.opscalehub.io_gitsecrets.yaml`).
3. Restore the controller's GPG identity `Secret` from backup (prereq #2), or —
   if that backup is also gone — generate a new controller identity and follow
   §C to rewrap.
4. Deploy `keyfold-controller`.
5. Re-apply the `GitSecret` manifests (a GitOps tool pointed at the same repo does this
   for you).
6. The controller reconciles identical `Secret`s.

Proven by `TestRecovery_ClusterRebuild_SameKeyReproducesData`.

## C — controller key lost

The controller identity is unrecoverable and there is no backup. As long as **any
other recipient** (a human operator, or the offline recovery key) can still
decrypt:

1. Generate a fresh controller identity:
   ```
   gpg --batch --passphrase '' --quick-generate-key 'keyfold-controller <ops@example.com>' default default never
   gpg --armor --export-secret-keys <new-fpr> > controller-key.asc
   ```
2. On a machine holding a surviving recipient's private key, add the new
   controller to every affected object and drop the lost one:
   ```
   keyfold recipients add <new-controller-fpr> --role controller \
     -f deploy/ --keyring envs/prod/keyring.yaml --write
   keyfold recipients remove <lost-controller-fpr> -f deploy/ \
     --keyring envs/prod/keyring.yaml --write
   ```
   (`keyfold --rewrap FILE --recipient …` sets a single object's whole list
   instead.) Only `spec.encryptedKey` changes — no value is re-encrypted.
3. Commit the rewrapped manifests; load `controller-key.asc` into the cluster as
   the controller's `Secret`; deploy.

Proven by `TestRecovery_ControllerKeyLost_HumanRewrapsToNewController`.

## D — operator leaves

Drop their fingerprint from every object they were a recipient of:

```
keyfold recipients remove <departing-fpr> -f gitsecret.yaml
```

(or, to set the whole list explicitly, `keyfold --rewrap gitsecret.yaml
--recipient <controller-fpr> --recipient <remaining-human-fpr> --recipient
<recovery-fpr>`).

Their key can no longer **unwrap the content key** from any version of the
object sealed after this rewrap.

What this does **not** do: `recipients remove` on the CRD path performs a
*rewrap* — it re-encrypts `spec.encryptedKey` to the new recipient set but keeps
the **same content key** and leaves every `spec.encryptedData` value untouched
(invariant #6). A departing operator whose key ever unwrapped that content key
(one `keyfold unseal`, or a copy of a historical `encryptedKey` wrapped
to them) may have kept it, and it still opens every `encryptedData` value that
has not since been **changed**. They can likewise still decrypt any version
already in Git history that was wrapped to them.

Follow the removal with **`keyfold rekey -f gitsecret.yaml`**: it re-encrypts
every value under a fresh content key (values unchanged), so a content key they
kept opens nothing in the current object. What it cannot undo is a value they
already *read*, or a historical version in Git. For a passive reviewer leaving
on good terms, `remove` + `rekey` is the standard offboarding. If they may have
kept the values themselves, treat it as §E (compromise): rotate the values at
their source.

> The CLI path differs. `git keyfold removeuser` (the `gpg` file backend) forces a
> full `rotate-keys` — a fresh content key, every matched file re-encrypted — so
> CLI recipient removal **is** a cryptographic revocation of access to current
> data. The CRD `recipients remove` is a rewrap, not a rotation; do not assume
> the two have the same semantics.

Proven by `TestRecovery_OperatorLeaves_RewrapDropsKeyUnwrap` (the removed key can
no longer unwrap the rewrapped `encryptedKey`); the residual-access limit is
covered by `TestRecovery_KeyCompromise_RewrapAloneIsInsufficient`.

## E — recipient key compromised

**The limit of the design, stated plainly:** multi-recipient GPG protects against
*loss* of a key, not *compromise*. A `--rewrap` stops the compromised key from
opening future object versions, but every prior version of that object lives in
Git history wrapped to the compromised key, and rewrapping cannot reach into
history. Anything ever committed to that object must be considered exposed.

Response:

1. **Rotate the secret values themselves** at their source (new DB password, new
   API token, …). This is the only step that actually restores confidentiality
   for data already in history.
2. Re-seal under a fresh content key, dropping the compromised recipient —
   either value by value (`keyfold recipients remove <compromised-fpr>`, then
   `printf %s "$NEW" | keyfold set DB_PASSWORD -f gitsecret.yaml` for each
   rotated value), or all at once with a normal `keyfold seal` run (not
   `--rewrap`):
   ```
   keyfold --namespace prod --name app-secrets \
     --recipient <controller-fpr> --recipient <human-fpr> --recipient <recovery-fpr> \
     --from-literal DB_PASSWORD=<new-value> ... > gitsecret.yaml
   ```
3. Commit and let it reconcile.
4. Revoke the compromised GPG key (`gpg --gen-revoke`) and distribute the
   revocation.

Proven by `TestRecovery_KeyCompromise_RewrapAloneIsInsufficient`, which asserts
both halves: the compromised key cannot open the rewrapped/re-sealed object, and
it *can* still open the pre-rewrap object (historical exposure is real).

## F — object rolled back in Git

A force-push or bad revert can make the apply path deliver an old `GitSecret`.
The controller will faithfully reconcile whatever it is given — it has no notion
of "newer". Recovery: restore the correct revision in Git and re-apply.
`status.sourceRevision` (the `Revision` column of `kubectl get gitsecret -o wide`)
shows which commit the live object was sealed from — see
[provenance.md](../architecture/provenance.md) and threat-model.md T10.

## G — repository lost

The ciphertext is the durable artifact. Recover the repo from a mirror or backup
(prereq #3), then proceed as normal. If no copy of the repo exists anywhere, the
secrets are gone — there is no key that helps, because there is no ciphertext to
apply it to. **This is why prereq #3 is not optional.**

## H — read the values without a cluster

Every cluster is gone, or you simply need the database password now. On a
machine holding **any one** recipient's private key — typically the offline
recovery key — and a checkout of the repository:

```
keyfold unseal -f deploy/prod/db-creds.yaml | jq .          # all values, JSON
keyfold unseal -f deploy/prod/db-creds.yaml --key DB_PASSWORD | pbcopy
keyfold unseal -f deploy/prod/db-creds.yaml --format env > /dev/shm/db.env
```

Nothing else is involved: no cluster, no controller, no network. Values go to
stdout only, and `unseal` refuses to print to a terminal unless you pass
`--show`, so they don't land in scrollback by accident — pipe them where they
are needed. Where they end up after that (a file, a clipboard) is yours to
clean up.

If your keyring holds none of the object's recipient keys, the error lists
the fingerprints (and roles) it is wrapped to, so you know which key to fetch.

---

## Drills: prove it on a schedule

The guarantees above are tested in CI, but your keys and cluster aren't.
Run [`examples/drills/recovery.sh`](../../examples/drills/recovery.sh)
regularly, for example monthly or after every keyring change:

```sh
KEYRING=clusters/prod/keyring.yaml examples/drills/recovery.sh
```

It uses one throwaway Secret in a scratch namespace (`keyfold-drill`),
which it deletes afterwards, and it exits non-zero if any step fails:

1. seals a random canary to your keyring, applies it, and waits for the
   controller to create the Secret;
2. **lost cluster (§B):** recovers the value from the manifest offline,
   with your key alone;
3. **lost controller key (§C):** generates a throwaway replacement
   identity, then runs `recipients add` and `recipients remove`. Values are
   not re-encrypted, and the new key alone decrypts;
4. **fail closed:** applies the rewrapped object to the cluster that still
   runs the old controller. It must report `UnsealFailed` and keep the last
   good Secret;
5. cleans up.

The same script runs in Keyfold's own end-to-end tests on every change, so
the drill itself stays correct.

### Drilling the offline recovery key

The script uses your everyday key, never the recovery key: that key must
stay offline. Test the recovery key separately, on its own schedule, for
example twice a year, on a machine that never connects to the cluster or
the internet:

1. On a connected machine, seal a canary to the production keyring, and
   copy only `canary.yaml` and the `keyfold` binary to removable media:

   ```sh
   keyfold seal --namespace keyfold-drill --name canary --keyring keyring.yaml \
     --from-literal CANARY="$(head -c 18 /dev/urandom | base64)" > canary.yaml
   ```

2. On the offline machine, with the recovery key on its hardware token or
   in its keyring:

   ```sh
   keyfold unseal -f canary.yaml --key CANARY --show
   ```

   Compare the value with the one recorded at sealing time, by reading it
   aloud or comparing the first characters. Don't carry it back on the
   media.

3. Record the date and result, then destroy the canary. It is
   throwaway, but don't reuse it.

This proves the recovery key, its passphrase or PIN, and the `keyfold`
version on the offline machine still work together. If unsealing fails,
fix it now: the recovery key is the one recipient you only need in a
disaster.

---

## One-liner for the README

> Losing the Kubernetes cluster does not mean losing the secrets, as long as the
> Git repository and one authorized recipient private key survive.
