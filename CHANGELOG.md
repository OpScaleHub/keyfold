# Changelog

## Unreleased

## v0.12.16 — 2027-01-01

- Dependencies: `golang.org/x/crypto` 0.62.0 and `golang.org/x/net` 0.65.0 (#237).
- CI: fixed the release-time Helm chart annotation check so code PRs no longer fail after a release cut when *Unreleased* is empty (#238). Dependabot now ignores the Kubernetes 0.38.0 bump while controller-runtime is still on structured-merge-diff/v6 (#236).

## v0.12.15 — 2026-12-18

### Security

- **Controller image rebuilt with current Debian and Go security fixes.**
  The base images are refreshed (Go 1.27.5), and the build now installs
  Debian security updates published after the base image was made. This
  clears the fixable critical and high findings Artifact Hub reported for
  v0.12.14.
- **CodeQL action v4.39.7**, which fixes GHSA-r4rr-x8p7-qv2x (CI only).

### Changed

- **Releases are immutable.** The release is built as a draft and published
  only once binaries, SBOM, image and chart all shipped; from then on its tag
  and assets cannot change, and GitHub attests it (`gh release verify`).
- **CI: the merge gate fails unless every test job passed or was skipped**
  (#232). A macOS job that never got a runner was reported as "abandoned"
  and let through untested.
- **CI: macOS jobs that never get a runner are retried once**, macOS is
  pinned to `macos-26`, and the push to main after a merge-queue merge
  rebuilds on Linux only instead of repeating the full matrix.
- **Dependencies: Kubernetes libraries 0.37.4 and golang.org/x/crypto 0.61.0**
  (#228, #229).
- **Release workflow: action-gh-release v3.0.6** (#230).

## v0.12.14 — 2026-12-11

- Site: an 80-second explainer next to the cluster-lifecycle table on the landing page covers sharing a secret across clusters, recovery, and what removing a key does and does not undo (`docs/assets/video/`).

- Dependencies: `golang.org/x/crypto` 0.60.0 and `golang.org/x/net` 0.63.0 (#222); release workflow actions `softprops/action-gh-release` v3.0.5 and `sigstore/cosign-installer` v4.1.4 (#223).

- CNCF: Keyfold applied to the Sandbox ([cncf/sandbox#565](https://github.com/cncf/sandbox/issues/565)); the roadmap and the application record link it.

- Artifact Hub: the chart has the Official badge as well as Verified Publisher ([artifacthub/hub#4969](https://github.com/artifacthub/hub/issues/4969)). Outreach material for the Sandbox application is in [docs/cncf/outreach/](docs/cncf/outreach/).

## v0.12.13 — 2026-12-06

- Release: the controller image cross-compiles for arm64 instead of
  building under QEMU emulation, and reuses a build cache. The image job
  took about 20 minutes per release, almost all of it compiling arm64 Go
  under emulation.
- CNCF Sandbox: the maintainers agree to transfer the name, repository,
  domain and accounts; the application draft records that and the trademark
  search. New `docs/cncf/landscape.md` (Cloud Native Landscape entry) and
  outlined SVG logos in `docs/assets/brand/`.

## v0.12.12 — 2026-12-06

- CNCF Sandbox readiness: `MAINTAINERS.md` uses the columns the application
  form requires (Name, GitHub ID, Company/Organization), with each
  maintainer's employer rather than a GitHub organisation; the chart lists the
  maintainers by name on Artifact Hub; the sandbox application draft now
  follows the form field by field; new Day 0 General Technical Review at
  `docs/cncf/general-technical-review.md`.

- Site: the under-the-hood slides stay centred and fully visible in any window size (they ran off the screen in windows smaller than 1920×1080), and print or save as PDF with all 19 slides.

- Site: an "under the hood" slide walkthrough at `/under-the-hood/` (architecture, envelope, key lifecycle, multi-tenant admission, Git plugin, supply chain); the landing page now shows the latest release instead of a hard-coded version.

## v0.12.11 — 2026-12-06

### Added

- **The admission webhook can run with more than one replica.** Every
  replica's serving certificate is signed by the shared CA (v0.12.10), so the
  chart no longer refuses `webhook.enabled` with `replicaCount > 1`. With
  more than one replica it adds a PodDisruptionBudget (`minAvailable: 1`),
  requires leader election, and passes `--webhook-require-persistent-ca` so
  a replica fails to start rather than serve an untrusted certificate.

- **Artifact Hub metadata.** The chart lists the controller image for each
  release (so Artifact Hub scans it) and the release's changelog entries,
  both added by the release workflow (`hack/chart-release-annotations.py`),
  plus documentation, security and issue links, the GitSecret CRD, the
  security category and maintainer details.
- Contributed: a Flux example (`examples/flux`), an Argo CD health check
  for GitSecret (`docs/guides/argo-cd.md`), and a corrected
  `kubectl-keyfold` package comment.

### Fixed

- **The chart README's install command** pointed at
  `oci://ghcr.io/opscalehub/charts/keyfold-controller`, which does not
  exist; the chart is `oci://ghcr.io/opscalehub/charts/keyfold`. This is the
  README Artifact Hub shows.
- Flux example: the chart version (`0.1.0` was never published), the
  `keyfold seal` command, and placeholder values in the GitSecret format.
- Argo CD guide: a broken source link, an unsupported per-repository
  option, and an unneeded restart step.
- CodeQL no longer fails on merge-queue runs whose branch is deleted
  before the results are uploaded.

### Changed

- **Denials no longer show email addresses.** Since v0.12.10 a denial named
  each key with its full user ID; on a shared cluster that showed platform
  staff's emails to every tenant whose write was denied. It now gives the
  role and the name only.

## v0.12.10 — 2026-12-04

### Fixed

- **Admission no longer fails after every controller restart.** The webhook
  CA was generated per pod, and the new pod served a certificate the
  published `caBundle` did not trust until it won the leader lease, so
  every GitSecret write in the cluster was rejected for about 30 seconds on
  each restart, eviction or upgrade. The CA is now kept in the Secret
  `<release>-webhook-ca` and each start signs a new serving certificate with
  it. Without access to that Secret the controller falls back to a per-pod
  CA and logs why.
- **No refused connections during a rollout.** With the webhook on, the pod
  now waits `webhook.preStopSeconds` (default 5) before stopping, so the
  webhook Service stops routing to it before its port closes.

### Added

- **Role-based recipient policy and a cluster default.** Namespace
  annotations `keyfold.opscalehub.io/required-roles` and `allowed-roles`
  name roles from the recipient keyring instead of fingerprints, so a key
  rotation changes the keyring, not every namespace.
  `webhook.defaultPolicy.requiredRoles` / `allowedRoles` apply to
  namespaces without their own role annotations. Needs
  `webhook.recipientKeyring`; refused without it.
- **Denials name the key.** With a recipient keyring, admission errors give
  each fingerprint's role and user ID, and a substitution reports both the
  undeclared wrapped key and the declared key that isn't wrapped.
- `git keyfold status --check` exits 1 when the repository key has drifted
  from its keyring source, so CI can enforce ADR-0008.

### Docs

- UPGRADING covers v0.12.6 to v0.12.10.
- A kustomize example for the recipient keyring ConfigMap, avoiding the
  load-restrictor and namespace-rename traps.
- Chart README: `helm template` needs `--kube-version`.
- `sync-recipients` names `.keyfold.yml` in its "commit" hint.

### Tests

- End-to-end: verified recipients on a real cluster. With
  `webhook.recipientKeyring` set, an honest object is admitted, a
  same-count recipient substitution is denied, and the namespace allow
  list applies to the real recipients.

## v0.12.9 — 2026-12-04

### Added

- **Verified recipients in the admission webhook** (threat T11): set
  `webhook.recipientKeyring` to a ConfigMap holding a keyring file and the
  webhook checks which keys each `encryptedKey` is really wrapped to. The
  wrapped set must equal `spec.recipients`, so a key substituted under an
  approved fingerprint is refused and the namespace required/allowed
  policy applies to the real recipients. Off by default; fails closed when
  on.

### Fixed

- **Docs state the limit of namespace recipient policy without a recipient
  keyring**: the required/allowed checks otherwise read the declared
  `spec.recipients`, which is only count-checked against the wrapped key.
- Docs audit: self-assessment, README and CI-verify guide brought up to
  v0.12.8.

## v0.12.8 — 2026-12-04

### Added

- **Per-namespace allowed recipients**: a Namespace annotated with
  `keyfold.opscalehub.io/allowed-recipients: "<fpr>,<fpr>"` makes the
  admission webhook refuse any GitSecret wrapped to a key not on the list
  (required recipients count as allowed). For shared, multi-tenant
  clusters. See docs/architecture/admission-webhook.md.
- **ADR-0009, multi-tenant clusters**: one shared controller; tenants are
  kept apart by the namespace-bound AAD and per-namespace recipient policy.

## v0.12.7 — 2026-12-03

### Added

- **Data format spec and conformance vectors**: docs/reference/format.md
  documents the envelope, the GitSecret fields and AAD, and the git plugin
  formats. `spec/vectors/envelope-v1.json` holds vectors that third-party
  sealers (browser, other languages) can test against, including cases
  that must fail. Keyfold's own tests check the same file, so a format
  change can't land silently.

## v0.12.6 — 2026-12-03

### Added

- **One recipient list for GitSecrets and the git plugin** (ADR-0008, #178):
  `recipients: {keyring, roles}` in `.keyfold.yml` takes the repository
  key's recipients from the keyring file by role. The default roles are
  human and recovery, never the controller. `git keyfold status` reports
  drift from the keyring, and the new `git keyfold sync-recipients`
  rewraps the key and records the list in `gpg_recipients`. While the
  keyring is the source, `adduser` and `removeuser` refuse, and
  `rotate-keys` refuses while the lists differ.

## v0.12.5 — 2026-12-03

### Changed

- **`.keyfold.yml` rejects unknown keys** (ADR-0008, step 1). Before, a
  misspelled key, for example `paterns:`, was silently ignored, and so was
  a key from a newer keyfold. Either could mean protecting less than the
  config says. Run `git keyfold status` after upgrading: if it fails with
  "field … not found", fix or remove that key. This applies to the global
  config (`~/.config/keyfold/config.yml`) as well.

## v0.12.4 — 2026-12-03

### Added

- `git keyfold verify --since <rev>` checks every commit in `<rev>..HEAD`,
  without the key, with the config at `<rev>` deciding first. A reusable
  GitHub Action, `OpScaleHub/keyfold/.github/actions/verify`, installs a
  checksum- and provenance-verified `git-keyfold` and runs it on pull
  requests, merge queues and pushes. See docs/guides/ci-verify.md (#177).
- `examples/drills/recovery.sh`, a recovery drill to run on a schedule. It
  covers sealing, offline recovery, controller-key rotation and
  fail-closed behaviour, and runs in the e2e tests. The disaster-recovery
  doc now has a procedure for drilling the offline recovery key (#179).
- ADR-0008 (proposed): the git plugin can take its recipients from the
  keyring file (#178).

## v0.12.3 — 2026-12-03

### Fixed

- The git hooks exit quietly on branches and commits without `.keyfold.yml`.
  Before, every checkout and pull there failed with "config: read
  .keyfold.yml: no such file". An invalid config still fails (#185).

### Added

- The Helm chart ships a `values.schema.json`. Helm now rejects misspelled
  keys and invalid values (for example `webhook.failurePolicy: Maybe`)
  before rendering, and Artifact Hub shows the documented values.

## v0.12.2 — 2026-12-03

### Fixed

- `keyfold help`, `-h` and `--help` print usage and exit 0. Before, `help`
  failed with "--namespace and --name are required", and `-h` printed Go's
  raw flag list. An unknown flag now points to `keyfold help` (#175).
- The git hooks say clearly when `git-keyfold` is not on `PATH`, and how to
  install it or skip once. They still block the commit or push, as before.
  Run `git keyfold init` to regenerate existing hooks (#176).

### Added

- [RELEASES.md](RELEASES.md): the versioning, support and compatibility
  policy. Kubernetes 1.34 or newer is supported, and the Helm chart now
  declares `kubeVersion: ">=1.34.0-0"`.
- Each release now attaches its SLSA provenance as `provenance-*.sigstore.json`
  bundles, for offline verification (#162).

## v0.12.1 — 2026-12-02

### Security

Found in a post-release review of the v0.12.0 changes:

- **`git keyfold verify`** used the plaintext allowlist from the commit being
  checked. A commit could add keys to the allowlist for a manifest the local
  config protects, and its plaintext would pass `verify`. The local config's
  manifests, allowlists and file-backend key now take precedence. `pre-push`
  already used the local allowlist, and it now checks the local config first
  for every path too.
- **Pre-commit** read a staged file's mode by passing its name to `git`,
  which treats `*`, `?` and `[` as patterns. A name like `a*` could pick up
  the mode of another file, such as `a!`. If that file was a symlink,
  pre-commit skipped encrypting the real file; `pre-push` still caught it.
  Paths are now matched literally.

### Fixed

- **Release workflow:** the GitHub release is created once, before the build
  jobs upload to it. Previously the parallel jobs raced to create it, and
  the losers failed before uploading their binaries.

### Tests

- CI renders the chart with `networkPolicy.enabled=true` and checks that the
  policy selects the controller and allows every port it opens.
- End-to-end checks that the apiserver refuses a GitSecret targeting a
  `kubernetes.io/service-account-token` Secret.

### Docs

- [UPGRADING.md](UPGRADING.md#upgrading-to-v012x) has a new section on upgrading to v0.12.

## v0.12.0 — 2026-12-02

Completes the remediation of the privately reported v0.11.0 audit
(v0.11.1 fixed the high-severity findings).

### Breaking / behaviour changes

See [Upgrading to v0.12](UPGRADING.md#upgrading-to-v012x) for what to do about each.

- **`kubectl keyfold encrypt-value` requires `metadata.namespace`**, and
  `apply`/`create`/`view` refuse a manifest without one (its values were not
  bound to any namespace). Set the namespace and re-encrypt;
  `KEYFOLD_ALLOW_UNNAMESPACED=1` reads a legacy manifest.
- **Config patterns:** `!negation`, `\` separators, `..`/`.` segments and
  `//` are now rejected instead of silently matching nothing. A trailing `/`
  (`secrets/`) now means "everything under it", and a leading `./` is
  accepted.
- **GitSecret CRD:** `spec.recipients` entries must be full fingerprints;
  `spec.target.type: kubernetes.io/service-account-token` is refused.
- **`removeuser`** refuses a fingerprint that is also in the machine-local
  global config (it would be merged straight back) -- remove it there first.
- **`keyfold` manifest/keyring parsing** refuses multi-document files,
  duplicate keys and inputs over 8 MiB.
- **Seal UI** answers only `localhost`, IP literals and
  `sealUi.allowedHosts` / `--allowed-hosts`, and requires
  `Content-Type: application/json` on `/api/seal`.

### Security

- **Controller memory:** the informer now caches only Secrets labelled
  `app.kubernetes.io/managed-by=keyfold-controller` instead of every Secret
  in the cluster; existing targets are labelled on their next reconcile.
- **Controller correctness:** target writes are a single update (no
  half-adopted state); renaming `spec.target.name` deletes the old Secret;
  failure paths set `Ready=False` and `observedGeneration`; apiserver errors
  in `.status` carry the reason and field paths only, never field values;
  Secrets the apiserver rejects (e.g. a `kubernetes.io/tls` missing a key)
  no longer requeue forever.
- **Unseal** requires `encryptedKey` to be public-key encrypted to at least
  one recipient (a clearsigned/literal blob no longer "decrypts").
- **Seal/Unseal/webhook limits agree:** Secret key names, entry count, value
  size and a 1 MiB total are enforced at seal time; recipients are
  canonicalised and de-duplicated.
- **Webhook:** validates spec structure; a malformed
  `required-recipients` namespace annotation is reported as such; the
  `caBundle` is re-injected every minute, so a recreated
  ValidatingWebhookConfiguration recovers without a restart.
- **Git hooks:** `pre-push` and `verify` enforce the local config as well as
  the one committed at each revision (deleting or narrowing it no longer
  exempts a commit); `pre-commit` only skips content that actually
  decrypts (a `RENC` prefix is not enough), preserves file modes, leaves
  symlinks alone, handles any path, and catches type changes.
- **Interrupted lock/unlock/rotate:** staging files are now named
  `.keyfold-tmp-*`, gitignored by `init`, and refused by `pre-commit`.
- **`rotate-keys`** rolls every file back to the old key if a write fails
  part-way, instead of leaving the repository split across two keys.
- **Pattern matching** is memoised: stacked `**` can no longer blow up.
- **gpg:** revoked/expired/invalid keys are not offered as recipients; user
  IDs are stripped of control characters before printing.
- **`kubectl keyfold`** refuses a `kubectl` resolved from a relative PATH.
- **`migrate -f DIR`** no longer follows symlinks.
- **`git` invocations** reject option-like revisions and use `--`.
- **File backend** warns when the key file is readable by others.
- **Seal UI:** DNS-rebinding guard, strict CSP and security headers, full
  server timeouts, concurrency slot taken before the body is read, secret
  inputs masked and cleared after sealing.
- **Chart:** optional controller `NetworkPolicy` (`networkPolicy.*`); the
  public-key publishing job can only modify its own ConfigMap; `/pubkey`
  server timeouts; the OCI chart is now **cosign-signed** (see SECURITY.md).

## v0.11.1 — 2026-12-02

### Security

Fixes from a privately reported audit of v0.11.0. Upgrade recommended.

- **Keyrings:** `--keyring http://…` is now refused; redirects may not leave
  https or the original host (closes a downgrade/MITM path to injecting a
  recipient, and SSRF via redirect); each keyring URL is fetched once per run.
- **Fingerprints are case-insensitive:** `adduser`/`removeuser` and config
  loading canonicalize to upper case, so a lowercase duplicate can no longer
  survive `removeuser` and keep a "removed" key wrapped.
- **`key_source` confinement:** a symlink anywhere along `key_source` is
  refused (it could redirect key reads/writes outside the repository);
  `key_source` may no longer contain `..` or control characters.
- **`.gitignore`:** keyfold refuses to append to a symlinked `.gitignore`.
- **gpg output is bounded** (4 MiB stdout) and `Decrypt` has a 60 s timeout,
  so a compressed-packet "bomb" in `spec.encryptedKey` cannot exhaust the
  controller's memory or stall its worker; the CRD caps `encryptedKey` at
  64 KiB.
- **Embedded keyring `publicKey`** must be public-key armor; private-key
  blocks are refused.
- **Recipient roles** parse case-insensitively and a duplicated fingerprint
  keeps `recovery` if any entry says so (the last-recovery-key guard can no
  longer be disarmed by a trailing duplicate).
- **pre-push** no longer lets the remote-supplied old OID choose the scanned
  range: an unknown or non-ancestor OID falls back to scanning every commit
  not already on a remote-tracking ref.
- **`repo_id`** is never inherited from the global config.
- **`unseal --format env`** refuses key names that are not valid environment
  variable names instead of emitting them unquoted.

## v0.11.0 — 2026-11-21

### Renamed to Keyfold (#108) — breaking; see UPGRADING.md

- The repository is now **[OpScaleHub/keyfold](https://github.com/OpScaleHub/keyfold)**
  (old URLs redirect) and the Go module path `github.com/OpScaleHub/keyfold`;
  the site moves to **keyfold.opscale.ir**. Signatures on releases from here on carry the
  new repository identity; v0.10.0 and earlier keep the old one (SECURITY.md).

- The project is now **Keyfold** ([ADR-0001](docs/adr/0001-product-name.md)):
  `git-secret` collided with an established, unrelated project in the same
  space. Binaries: `keyfold` (was `git-secret-seal`), `git-keyfold` (was
  `git-secret`), `kubectl-keyfold` (was `kubectl-secret`), `keyfold-controller`
  (was `git-secret-controller`); image `ghcr.io/opscalehub/keyfold-controller`;
  chart `oci://ghcr.io/opscalehub/charts/keyfold`.
- CRD API group `keyfold.opscalehub.io/v1alpha1` (kind `GitSecret` unchanged);
  annotations `keyfold.opscalehub.io/*`. Pre-rename annotation keys are still
  read (roles, provenance, a Namespace's required recipients).
- **`keyfold migrate -f PATH`** rewrites manifests to the new group in place —
  apiVersion and annotation keys only, comments and ciphertext untouched, no
  re-seal. The controller **adopts** a target `Secret` still controlled by
  the same-named pre-rename `GitSecret`, so migration never deletes a
  `Secret` and needs no `spec.target.adopt`.
- New repositories get `.keyfold.yml` and keys under `.keyfold/`; existing
  `.repo-enc.yml` repositories keep working unchanged (both files present is
  an error). `KEYFOLD_SKIP_HOOKS` / `KEYFOLD_CONFIG_DIR` replace
  `SECRETIZE_SKIP_HOOKS` / `REPO_ENC_CONFIG_DIR`, which are still honoured.
  Re-run `git keyfold init` per repository to rewrite hooks that exec the old
  binary name.
- `keyfold seal …` is the explicit form of the default sealing command.
- Unchanged, permanently: the `RENC` envelope, the `repo-enc:v1:` value
  prefix, AAD layouts, the wrapped-key format.

### Added

- **`keyfold unseal -f FILE`** (#109): read a `GitSecret`'s values with any one
  recipient's private key — disaster recovery with no cluster at all. JSON by
  default (lossless), `--format env`, or `--key K` for one raw value. Stdout
  only; refuses to print to a terminal without `--show`. A keyring holding none
  of the recipient keys gets an error naming the fingerprints and roles needed.
  New disaster-recovery scenario **H**.
- **`keyfold set KEY -f FILE`** and **`keyfold rekey -f FILE`** (#110). `set`
  changes or adds one value (read from stdin or `--value-file`, never argv)
  without re-entering the others; `rekey` re-encrypts every value under a fresh
  content key so a content key a removed recipient kept opens nothing current.
  Both re-wrap to the object's existing `spec.recipients` and keep its target
  and roles; `set` re-stamps provenance. The recipient-lifecycle and
  disaster-recovery docs now distinguish **rewrap** (who can unwrap), **rekey**
  (new content key, same values) and **secret rotation** (new values at source).
- **Bulk recipient changes** (#111): `keyfold recipients add|remove|list` take
  repeated `-f` and directories; `--write` rewrites in place, `--dry-run`
  previews. Every file is computed first — one failure writes nothing — and
  objects already in the desired state are left alone.
- **`--keyring` public keys** (#111): on `seal`, `--rewrap` (which previously
  ignored `--keyring`) and `recipients`, embedded `publicKey`s are used for that
  run from a scratch keybox, never imported into your keyring. Each must be
  exactly the key its fingerprint names (also enforced for `keyfold ui`).
  Rewrap failures now say whether you lack a recipient's private key or a
  public key.

### Removed

- **`git-secret-server`** (the External Secrets Operator webhook bridge), its
  container image, Helm chart and release binaries (#107). Deprecated since the
  `GitSecret` CRD shipped; v0.10.0 is its last release. Its server-only helpers
  went with it: `gitutil.Clone`/`CloneContext` (and the SSH `accept-new`
  host-key fallback), `gitutil.RepoRootAt`, `cli.LoadAt`. See UPGRADING.md for
  moving a workload to a `GitSecret`.

### Changed — Helm chart (#106)

- **Installs under Pod Security `restricted`.** Every pod sets
  `seccompProfile: RuntimeDefault`; previously the controller, seal-UI and
  publish-pubkey Job were all rejected and the install failed on its
  post-install hook.
- **No more doubled names.** A release whose name contains the chart name is
  used as-is (`helm install keyfold …` yields `keyfold`, `keyfold-webhook`, …).
- **Controller pods are selected by `app.kubernetes.io/component: controller`**,
  so the controller Deployment and the webhook/pubkey/metrics Services no longer
  also match the seal-UI and publish-Job pods.
- **Metrics are authenticated by default**: HTTPS (self-signed) with each
  scrape's token checked by `TokenReview` + `SubjectAccessReview`; a
  `keyfold-metrics-reader` ClusterRole is provided. `metrics.secure: false`
  keeps plain HTTP. Implemented on client-go directly
  (`internal/metricsauth`) rather than controller-runtime's filter package,
  which would add `k8s.io/apiserver` and ~30 MB to the controller binary.
- **The in-cluster seal UI requires `sealUi.keyringConfigMap`**, and
  `keyfold ui --isolated-keyring` refuses to start unless every keyring
  entry carries its `publicKey`. Previously the default configuration failed
  every seal (`can't create directory …/.gnupg: Read-only file system`).
- Chart README: the `--rewrap … > gitsecret.yaml` example truncated its own
  input; the stale "no per-namespace restriction" note is replaced with
  `watchNamespaces`.

### Testing

- **End-to-end on kind in CI** (#116): `test/e2e/e2e.sh` installs the chart
  under Pod Security `restricted` and asserts 16 checks — the Kubernetes example
  (`examples/kubernetes/demo.sh`, now runnable), public-key discovery, readiness,
  self-heal, webhook denials, ciphertext binding, a non-recipient controller
  keeping the last `Secret`, recovery-key rewrap to a replacement controller via
  `--keyring` (values byte-identical, recovery keyring untouched), the in-cluster
  sealing UI and authenticated metrics. Part of the `CI status` gate.

### Documentation

- **Restructured** (#114). The README is 122 lines (from 465): what Keyfold is,
  why, install, a short example and a docs map. Its CLI detail moved to
  [docs/reference/](docs/reference/) (`keyfold`, `git keyfold`,
  `kubectl keyfold`); new [Git plugin getting-started](docs/getting-started/git-plugin.md).
  The [Kubernetes quickstart](docs/getting-started/quickstart.md) is rewritten
  Helm-first and seals to controller + recovery + you from the first command,
  ending with an offline `unseal` — run verbatim against a cluster. Decision
  records are back ([docs/adr/](docs/adr/), 0002–0007); the design history is
  a short page linking them. Stale statuses, issue numbers and
  Argo CD–specific wording removed from the user docs. Corrected: the Git
  plugin's `gpg` backend is not what lets `keyfold-controller` decrypt — the
  two use independent keys. Chart NOTES teach recovery-key sealing; the
  controller logs its fingerprint at startup; `rekey`/`set` accept `--keyring`.
  Found: the repository has no `LICENSE` file (#129).
- **[docs/concepts.md](docs/concepts.md)** (#113): the model in one page — the
  envelope, the two independent key hierarchies (GitSecret objects vs.
  repository files), who can do what (a new cluster's public key cannot add
  itself), what seal / rewrap / rekey / set / secret rotation / unseal each
  change, loss vs. compromise, and a glossary. Linked from the README, docs
  index, quickstart, overview and landing page. "rewrap" is now spelled one way
  everywhere.

### Fixed

- **Small fixes** (#112): provenance is no longer marked `-dirty` by untracked
  files (the usual `keyfold seal … > new.yaml` created one); `git keyfold
  verify` in a repository with no commits says so instead of "OK"; sealed
  manifests no longer carry empty `status: {}` / `target: {}`; the `Target`
  column shows the effective Secret name even when it defaults to the
  object's name (new `status.targetName`, additive); the controller reports
  Ready only while the apiserver answers and its informer cache has synced
  (it used to report Ready while unable to reach the apiserver; liveness is
  unchanged, so an unreachable API marks the pod NotReady without restarting
  it); `--rewrap` errors explain a missing key.
  CI and releases build with Go 1.27, matching the images (`go.mod` minimum
  stays 1.26).
- **Admission webhook no longer decrypts, and no longer rejects objects it
  cannot decrypt (#105).** The recipient-count check ran `gpg --list-packets`,
  which attempts decryption: with this controller's key among the recipients
  it unwrapped the content key on every admission request; without it gpg
  exited 2 and the webhook denied the object with a raw gpg error — breaking
  multi-cluster objects and recovery re-applies. It now uses
  `gpg --list-only --list-packets`, which reads only the packet headers.

## v0.10.0 — 2026-09-03

### Whole-file encryption binds the repository (#79)

- A ciphertext blob sealed in one repo now fails authentication if dropped into
  another that merely shares the key. `init` generates a random `repo_id`,
  commits it in `.repo-enc.yml`, and whole-file encryption folds it into the
  AEAD's additional-authenticated-data (a v2 envelope, which also authenticates
  the envelope header). Repos created before this keep sealing/reading v1
  (path-only AAD) unchanged — no migration is forced; opt in with a fresh `init`
  or by adding `repo_id` and running `rotate-keys`. **Don't change `repo_id`
  once set** — existing v2 blobs would stop verifying.
- This does not add freshness: rolling a tracked file back to an earlier
  ciphertext for the same path still authenticates (no counter on the CLI path).
  New `threat-model.md` **T10-CLI** row.
- Documented the AES-GCM 96-bit-nonce ceiling that keeps it off the default path
  (`crypto.Default` is always XChaCha20-Poly1305 for new seals).

### CI/CD & supply-chain hardening (#78)

- Every third-party GitHub Action is pinned to a commit SHA; `.github/dependabot.yml`
  keeps the pins, Go modules, and Docker base images current (the Kubernetes
  client stack is its own group — see #86).
- `release.yml` runs with a default-deny token (`permissions: {}`), and every
  released binary now carries a signed **SLSA build-provenance** attestation
  (`gh attestation verify …`); container images are signed keyless with
  **cosign** and carry provenance + SBOM attestations. An SPDX SBOM of the
  module graph is attached to each release. See SECURITY.md → "Verifying a
  release".
- Dockerfile base images pinned by digest. CI gained advisory `govulncheck` +
  Trivy scans, runs the race detector on Linux, and fails if the GPG test suite
  is silently skipped there.

### Controller hardening (Beta → GA, #77)

- **Reconcile no longer self-triggers.** The reconciler wrote `status.lastSyncTime`
  on every pass; that write returned through its own watch and re-enqueued the
  object, so a steady-state `GitSecret` reconciled forever. Status is now written
  only when a field other than `lastSyncTime` changes.
- **Webhook now requires `replicaCount: 1`.** The serving cert is per-pod and the
  `ValidatingWebhookConfiguration.caBundle` holds one CA; the chart refuses
  `webhook.enabled` with more than one replica, and the CA injector is
  leader-gated. Reconcile HA via leader election is unchanged.
- **Tighter controller RBAC.** Dropped unused verbs (`secrets: delete`,
  `gitsecrets: update/patch`); scoped `validatingwebhookconfigurations`
  `update/patch` to the controller's own config by name. New `watchNamespaces`
  value confines the cache and Secret RBAC to a fixed namespace list
  (`--watch-namespaces`).
- New [UPGRADING.md](UPGRADING.md): the `v1alpha1` "additive only" compatibility
  policy.

### Deprecations

- **`git-secret-server` (the ESO webhook bridge) is now explicitly deprecated.**
  It is superseded by the native `GitSecret` CRD + `git-secret-controller`. The
  binary, image, and Helm chart are still published so existing External Secrets
  Operator users are not broken, and it receives security fixes only — no new
  features. New deployments should use the `GitSecret` CRD. The chart is marked
  `deprecated: true`.

### Docs

- Landing page: corrected the hook-skip note — only `SECRETIZE_SKIP_HOOKS=1`
  skips hooks; the ambient `CI` variable deliberately does not (it previously
  implied `CI=1` would). Rewrote the `GitSecret` section to stand on its own —
  no competitor named.
- `disaster-recovery.md` / `recipient-lifecycle.md`: clarified that CRD
  `recipients remove` performs a *rewrap* (same content key, `encryptedData`
  untouched), not a content-key rotation — a removed recipient who cached the
  content key can still decrypt values that have not since changed. The CLI
  `git secret removeuser` still forces a full `rotate-keys` and is unchanged.
- `threat-model.md` T11 (recipient substitution) reworded "Handled" →
  "Partial" — `sealer.VerifyRecipients` is a count check, not per-fingerprint
  authentication.
- `overview.md`: on unseal failure the controller leaves the last-written
  target `Secret` in place (fail-safe) — documented, with how to force removal.

## v0.9.0 — 2026-08-28

### `git-secret-seal ui`

- A public-key-only web form for producing `GitSecret` manifests, for people who
  would rather not drive the CLI. It never decrypts, never touches the Kubernetes
  API, and never persists anything — the output is a manifest you review and
  `kubectl apply` yourself.
  - Run locally: `git-secret-seal ui` (binds `127.0.0.1:8765`).
  - Run in-cluster: chart `sealUi.enabled` deploys it (`automountServiceAccountToken:
    false` — it cannot reach the API), reached only by `kubectl port-forward`.
  - `--keyring FILE|URL` pre-fills the recipient picker; keyring entries may carry
    an armored `publicKey` so in-cluster sealing needs no operator keyring.
- The controller image now bundles the `git-secret-seal` binary.
- `git-secret-seal ui` sets up its own isolated GNUPGHOME when the keyring
  carries public keys, so the in-cluster deployment works on a read-only root
  filesystem.

### Hardening (pre-freeze audit)

- `git-secret-seal ui` bounds a single `/api/seal` request (key count + total
  value bytes) to the same limits the sealer enforces per object.
- `gpgutil.CountRecipients` — the admission-webhook recipient check, which parses
  the object's attacker-controlled `encryptedKey` — runs under a 5s timeout; the
  `ValidatingWebhookConfiguration` gets `timeoutSeconds: 10`.
- `--keyring` URL fetches stop after 3 redirects.

### Docs

- `docs/architecture/admission-webhook.md` records the live end-to-end
  verification of the validating webhook against a real cluster (2026-08-28).

## v0.8.0 — 2026-08-27 — security hardening (#38–#58)

A backlog reset focused on making the `GitSecret` CRD a defensible
production-grade integration. No breaking changes; additive CRD fields only
(`spec.recipients`, `spec.target.adopt`, `status.recipients` /
`status.recipientCount` / `status.sourceRevision`).

### Security & docs

- **Threat model** (`docs/security/threat-model.md`), **design rationale**
  (recovered ADR reasoning), **disaster-recovery runbooks**, **recipient &
  key lifecycle**, **multi-cluster** and **cluster keyring** notes, and
  `SECURITY.md`. The repo previously had no security documentation.
- Recovery scenarios A–E are covered by tests in
  `internal/sealer/recovery_test.go` — the loss-vs-compromise distinction is
  explicit and asserted.

### Controller

- Refuses to adopt/clobber a `Secret` it does not own — reports a
  `TargetConflict` condition instead. Opt in per target with
  `spec.target.adopt: true`.
- Bounds on `spec.encryptedData` (≤1024 entries via CRD `maxProperties`;
  ≤1 MiB per encoded value) so a malformed object can't force unbounded
  decryption.
- Mirrors the recipient set into `status.recipients` / `status.recipientCount`
  (new `Recipients` printer column); logs a warning if `spec.recipients` and
  the wrapped blob disagree.

### `git-secret-seal`

- `spec.recipients` is written into every sealed manifest.
- `recipients list|add|remove` subcommand — mutate the recipient set of an
  existing manifest without retyping it; refuses to drop the last recipient or
  the last `recovery`-role recipient without `--force`.
- Recipient roles (`human` / `controller` / `recovery` / `deprecated`) recorded
  in the `git-secret.opscalehub.io/recipient-roles` annotation.
- `--keyring FILE` resolves recipients (and roles) from a committed keyring file.
  `--keyring` also accepts an `http(s)://` URL, and keyring entries may carry an
  armored `publicKey`.
- `git-secret-seal ui` — a public-key-only web form for producing GitSecret
  manifests. Never decrypts, never touches the cluster API, never persists. Run
  locally (`127.0.0.1:8765`) or in-cluster via the chart's `sealUi.enabled`
  (reached by `kubectl port-forward`).

### `git-secret-controller`

- `--print-public-key` — import the configured key and print its fingerprint +
  armored public key, for handing to whoever seals to this controller.
- `--serve-pubkey-address` — serve `GET /pubkey` (fingerprint + armored public
  key) for discovery. Chart: `servePubKey.enabled`.
- `--publish-public-key-configmap` — one-shot: upsert a ConfigMap with the
  fingerprint + public key, then exit. Chart: `publishPublicKey.enabled` runs it
  as a post-install/upgrade hook Job.
- `--enable-webhook` — an optional validating admission webhook for `GitSecret`
  that rejects a `spec.recipients` / `encryptedKey` mismatch and enforces a
  per-namespace required-recipient set. Self-signed cert managed by the
  controller, no cert-manager. Chart: `webhook.enabled`.

### CLI

- `git secret init` prints a nudge when it falls back to the `file` backend,
  which is incompatible with automated consumers.

### Provenance

- `git-secret-seal` stamps `git-secret.opscalehub.io/source-revision` /
  `source-repo` from the current Git HEAD (override `--source-revision`, disable
  `--no-provenance`); the controller mirrors the revision to
  `status.sourceRevision` (a `Revision` printer column).
