# Upgrading Keyfold

This document is the compatibility contract. It covers the `GitSecret` CRD +
`keyfold-controller`; the CLI / Git-hook side is versioned by the same tags but
has no cluster state to migrate.

## Versioning

Releases are `vMAJOR.MINOR.PATCH`. The project is pre-1.0, so MINOR bumps may
carry behaviour changes — each one is called out in [CHANGELOG.md](CHANGELOG.md).
The Helm chart version tracks the release tag; the controller image and chart for
a given tag are built and tested together and are expected to be deployed
together.

## The `GitSecret` API

The CRD has one version, `v1alpha1`, and it is both the served and the stored
version. There is **no conversion webhook** and none is planned while there is a
single version.

**Compatibility policy for `v1alpha1`:**

- Changes within `v1alpha1` are **additive only** — new optional `spec` / `status`
  fields, new printer columns, relaxed validation. An object written by an older
  `keyfold` keeps reconciling unchanged after a controller upgrade.
- An existing field's meaning, type, or default will **not** change under
  `v1alpha1`. A change that would require one is introduced as a new version
  (`v1alpha2` / `v1`) with a conversion path and a migration note here — it will
  not be a silent break of `v1alpha1`.
- `spec.encryptedData` / `spec.encryptedKey` are opaque ciphertext produced by
  `keyfold`; their envelope format is versioned independently inside the
  blob (`crypto/envelope.go`) and old envelopes stay decryptable — see the
  "cipher agility" tests in `crypto/`.

**When a new API version is introduced**, this document will gain a section with:
the field-by-field mapping, whether the conversion is automatic (conversion
webhook) or a one-time re-seal, and the release in which `v1alpha1` stops being
served.

## Upgrade procedure

1. `helm upgrade` the chart. The CRD ships with the chart under `crds/`; Helm
   installs a CRD but does **not** upgrade one it already owns — apply
   `charts/keyfold/crds/gitsecret.yaml` (or
   `config/crd/bases/...`) yourself when a release changes it (the CHANGELOG
   says when).
2. The controller re-imports its GPG key and re-reconciles every `GitSecret` on
   start. Target Secrets are owned objects and are re-created if missing.
3. If you changed `webhook.enabled`, note it requires `replicaCount: 1` (see
   [docs/architecture/admission-webhook.md](docs/architecture/admission-webhook.md)).

## Upgrading to v0.12.6 – v0.12.10

Nothing is required: every change below is opt-in or transparent. In order:

- **v0.12.6**: `.keyfold.yml` may take its recipients from a keyring file
  (`recipients: {keyring, roles}`, ADR-0008). Existing `gpg_recipients`
  keep working. To switch, add `recipients:`, run `git keyfold status`, then
  `git keyfold sync-recipients` if it shows drift.
- **v0.12.7**: the data format is specified, with conformance vectors
  (`docs/reference/format.md`, `spec/vectors/`). No behaviour change.
- **v0.12.8**: the Namespace annotation `keyfold.opscalehub.io/allowed-recipients`
  (ADR-0009). Unset means no limit.
- **v0.12.9**: `webhook.recipientKeyring` verifies which keys each
  `encryptedKey` is wrapped to. Off by default. When you turn it on, objects
  without `spec.recipients` (sealed by Keyfold before v0.8) are refused:
  re-seal them first.
- **v0.12.10**: the webhook keeps its CA in the Secret `<release>-webhook-ca`,
  so a controller restart no longer rejects GitSecret writes until the new
  CA is injected. The chart adds the RBAC. Helm does not delete that Secret
  on uninstall; delete it by hand if you remove keyfold. `git keyfold status
  --check` exits 1 on recipient drift. Role-based namespace policy
  (`required-roles`, `allowed-roles`) and a cluster default
  (`webhook.defaultPolicy`) are new and opt-in; both need
  `webhook.recipientKeyring`.

## Upgrading to v0.12.5: strict `.keyfold.yml`

`.keyfold.yml` and the global config now reject unknown keys, which were
silently ignored before. After upgrading `git-keyfold`, run
`git keyfold status` in each repository. If it reports
`field <name> not found`, the key was never doing anything: fix the
spelling or remove it. Nothing else changes, and no files need
re-encrypting.

## Upgrading to v0.12.x

v0.12.0 completes the fixes from the v0.11.0 security audit. Most of it is
hardening you won't notice, but a few checks that used to be loose are now
enforced. Go through this list before you upgrade the CLI tools or the Helm
chart.

### 1. Before upgrading: what can break

#### `kubectl keyfold` manifests need a namespace

`encrypt-value` now requires `metadata.namespace`, because the encrypted
values are bound to it. `apply`, `create` and `view` refuse a manifest without
one.

**Do this:** add `metadata.namespace` to each manifest and run
`encrypt-value` again. To read an old manifest once, for example to copy its
values, set `KEYFOLD_ALLOW_UNNAMESPACED=1` for that single command.

#### Config patterns are validated

In `.keyfold` patterns, `!negation`, `\` separators, `.` or `..` segments and
`//` used to match nothing without warning. They are now errors.

Two pattern forms changed meaning:
- A trailing `/` (`secrets/`) now means everything under that directory.
- A leading `./` is now accepted.

**Do this:** run `git keyfold verify` once after upgrading. Any pattern it
rejects never matched anything, so either fix it or remove it.

#### GitSecret CRD

- Each `spec.recipients` entry must be a full 40-character fingerprint, not a
  short key ID.
- `spec.target.type: kubernetes.io/service-account-token` is refused.

**Do this:** upgrade the CRD with the chart, which ships it in `crds/`. Helm
does not upgrade CRDs by itself, so apply it yourself:

```sh
kubectl apply -f charts/keyfold/crds/gitsecret.yaml
```

Then re-seal any GitSecret that the apiserver now rejects.

#### Seal UI

The seal UI now only answers requests addressed to `localhost`, to an IP
address, or to a hostname you list. `/api/seal` also requires
`Content-Type: application/json`.

**Do this:** if you serve the UI behind an Ingress or under a custom
hostname, list that hostname:

```sh
helm upgrade keyfold ./charts/keyfold --reuse-values \
  --set sealUi.allowedHosts='{seal.example.com}'
```

For `keyfold ui`, pass `--allowed-hosts seal.example.com`. Scripts that call
`/api/seal` must send the JSON Content-Type header.

#### `removeuser` and the global config

`removeuser` refuses a fingerprint that is also in your machine-local global
config, because it would be merged straight back. Remove it there first.

#### `keyfold` input parsing

Manifest and keyring files that contain several YAML documents, duplicate
keys or more than 8 MiB are refused.

### 2. What happens on the first reconcile (no action needed)

- The controller now only caches Secrets labelled
  `app.kubernetes.io/managed-by=keyfold-controller`, and labels each target
  Secret on its next reconcile. Existing targets keep working.
- Renaming `spec.target.name` now deletes the Secret written under the old
  name.
- Interrupted `lock`, `unlock` or `rotate` runs now leave temporary files
  named `.keyfold-tmp-*`. `git keyfold init` gitignores them; in an existing
  repository, add `.keyfold-tmp-*` to `.gitignore` yourself.

### 3. Optional: turn on the new protections

- `networkPolicy.enabled=true` limits the controller's network traffic. Set
  `networkPolicy.apiServerCIDRs` to your apiserver addresses.
- The OCI Helm chart is now cosign-signed. See
  [SECURITY.md](SECURITY.md#verifying-a-release) for how to verify it
  before installing.

See the [CHANGELOG](CHANGELOG.md#v0120--2026-12-02) for the full list.

## Upgrading from v0.10.x: the Keyfold release

The project is renamed from **git-secret** to **Keyfold**
([ADR-0001](docs/adr/0001-product-name.md)). This is the one release that
changes names; every ciphertext stays valid and **nothing is re-sealed**.

### What changes

| | v0.10.x | now |
|---|---|---|
| Sealing CLI | `git-secret-seal` | `keyfold` (`keyfold seal`, `recipients`, `ui`, `migrate`) |
| Git plugin | `git-secret` → `git secret …` | `git-keyfold` → `git keyfold …` |
| kubectl plugin | `kubectl-secret` → `kubectl secret …` | `kubectl-keyfold` → `kubectl keyfold …` |
| Controller image | `ghcr.io/opscalehub/git-secret-controller` | `ghcr.io/opscalehub/keyfold-controller` |
| Helm chart | `oci://ghcr.io/opscalehub/charts/git-secret-controller` | `oci://ghcr.io/opscalehub/charts/keyfold` |
| CRD API group | `git-secret.opscalehub.io/v1alpha1` | `keyfold.opscalehub.io/v1alpha1` (kind `GitSecret` unchanged) |
| Annotations | `git-secret.opscalehub.io/*` | `keyfold.opscalehub.io/*` — old keys still **read** |
| Repo config | `.repo-enc.yml`, keys under `.repo-enc/` | new repos: `.keyfold.yml`, `.keyfold/`; existing repos keep the old names, untouched |
| Env vars | `SECRETIZE_SKIP_HOOKS`, `REPO_ENC_CONFIG_DIR` | `KEYFOLD_SKIP_HOOKS`, `KEYFOLD_CONFIG_DIR` — old names still honoured |
| `git-secret-server` | deprecated | **removed** (v0.10.0 is its last release) |

Never changed: the `RENC` envelope, the `repo-enc:v1:` per-value prefix, the
authenticated-data layouts, the wrapped-key format.

### CLI and Git hooks (each repository)

Install the new binaries, then run `git keyfold init` once in each repository.
Installed hooks call the binary by name, so pre-rename hooks (which exec
`git-secret`) fail — closed, blocking commits and pushes — until `init`
rewrites them; `init` recognises and replaces them rather than chaining them.
Your config, key and history are not touched. Renaming `.repo-enc.yml` to
`.keyfold.yml` is optional (`git mv`); keep `key_source` as it is.

### Cluster: move objects to the new API group

A new API group is a new CRD, so each `GitSecret` moves once. A GitSecret's
ciphertext is bound to `namespace/name/key`, never to the group, so moving it
is a text rewrite — no recipient needs to be present and no value is
re-sealed. The target `Secret`s stay in place throughout.

1. **Rewrite the manifests** in Git (apiVersion and annotation keys only;
   comments and ciphertext untouched; idempotent):

   ```bash
   keyfold migrate -f deploy/ --dry-run   # review
   keyfold migrate -f deploy/
   ```

   Namespaces carrying the required-recipients annotation are migrated too.
2. **Stop the old controller**, leaving its CRD and objects in place:
   `helm uninstall git-secret-controller -n <ns>` (Helm does not delete CRDs).
3. **Install the new chart** with the same GPG key Secret:

   ```bash
   helm install keyfold oci://ghcr.io/opscalehub/charts/keyfold \
     --namespace <ns> --set gpgPrivateKey.existingSecret=<existing-key-secret>
   ```
4. **Apply the migrated manifests** (or let your GitOps tool sync them). For
   each object, the new controller finds the target `Secret` still controlled
   by the pre-rename `GitSecret` of the same name, takes it over, and
   reconciles it — no `spec.target.adopt` needed. Only that exact predecessor
   (same namespace, same name, kind `GitSecret`, old group) is adopted.
5. **Remove the old objects and CRD** once `kubectl get gitsecrets.keyfold.opscalehub.io -A`
   shows them `Ready`:

   ```bash
   kubectl delete crd gitsecrets.git-secret.opscalehub.io
   ```

   The `Secret`s no longer reference the old objects, so nothing is
   garbage-collected.

Between steps 2 and 4 nothing reconciles; existing `Secret`s keep serving
workloads, and only changes made in that window wait for step 4.

### Chart changes that come with this release

- Resource names are no longer doubled: release `keyfold` yields `keyfold`,
  `keyfold-webhook`, `keyfold-pubkey`, `keyfold-seal-ui`, `keyfold-metrics`.
  Update anything outside the chart that referenced old names (a
  `ServiceMonitor`, `NetworkPolicy`, scripts).
- Pods meet Pod Security `restricted` (`seccompProfile: RuntimeDefault`).
- Controller pods are selected by `app.kubernetes.io/component: controller`.
- **Metrics are authenticated by default** (`metrics.secure: true`): HTTPS
  (self-signed) behind `TokenReview` + `SubjectAccessReview`. Bind the
  `keyfold-metrics-reader` ClusterRole to your scraper, or set
  `metrics.secure: false`.
- `sealUi.enabled` requires `sealUi.keyringConfigMap`, every entry carrying
  its `publicKey`.
- The public-key ConfigMap default is `keyfold-pubkey`
  (`publishPublicKey.configMapName`).

### `git-secret-server` users

Removed. Seal each secret as a `GitSecret` (`keyfold seal`, multi-recipient,
with the controller's fingerprint among the recipients), apply it with
`spec.target.adopt: true` to take over the `Secret` the `ExternalSecret`
created, then delete the `ExternalSecret`. v0.10.0 artifacts remain
available but receive no fixes.

## Downgrade

Additive-only means a downgrade is safe for objects that do not use fields the
older controller lacks: it ignores unknown `status` fields, and an unknown
optional `spec` field set by a newer `keyfold` is preserved by the
apiserver but not acted on. Re-seal with the matching `keyfold` version
if in doubt.
