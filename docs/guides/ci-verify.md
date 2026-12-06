# Block plaintext in CI with `git keyfold verify`

The git hooks protect only the machines that have them installed. Someone
can still commit with `--no-verify`, or from a machine without the hooks.
A CI check closes that gap on the server: every pull request, merge-queue
entry and push is checked before it can merge.

## What the check does

`git keyfold verify --since <base>` checks **every commit** in
`<base>..HEAD`, not only the tip. Plaintext that one commit adds and a
later commit deletes is still in the history, so it is still reported.

- **It needs no key.** It checks that each protected file is a well-formed
  Keyfold envelope, and that Kubernetes manifests listed in
  `k8s_secret_paths` carry no plaintext values. This is the same check the
  `pre-push` hook makes. Plain `git keyfold verify` (without `--since`)
  goes further and authenticates every file at HEAD, so it needs the key.
  Don't give CI the key just for this.
- **The base decides the policy.** The `.keyfold.yml` committed at
  `<base>` is applied first. A pull request cannot exempt its own
  plaintext by narrowing or deleting the config. Protection it *adds*
  applies too.
- **Exit codes:** 0 clean; 3 plaintext found, with each file and commit
  listed; 1 any other error.

`--since` needs git-keyfold v0.12.4 or later.

## GitHub Actions

```yaml
name: keyfold
on:
  pull_request:
  merge_group:
  push:
    branches: [main]
permissions:
  contents: read
  attestations: read
jobs:
  verify:
    name: keyfold verify
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4          # pin to a commit SHA
        with:
          fetch-depth: 0                   # the whole range must be present
      - uses: OpScaleHub/keyfold/.github/actions/verify@v0.12.8  # or a commit SHA
        with:
          version: v0.12.8
```

The action:

1. downloads `git-keyfold` for the runner from the Keyfold release;
2. checks its `.sha256` file;
3. checks its SLSA build provenance with `gh attestation verify`. The
   binary must have been built by Keyfold's own release workflow;
4. runs `git keyfold verify --since <base>`. The base is the pull
   request's base commit, the merge-queue base, or the push's previous
   tip. For a new branch it is the merge base with the default branch.
   Set the `since` input to override it.

It supports Linux and macOS runners, on x64 and ARM64.

### Make it required

Add the job as a required status check, so a failing check blocks the
merge:

- **Branch protection:** Settings → Branches → the rule for `main` →
  Require status checks → add `keyfold verify`.
- **Rulesets:** Settings → Rules → the ruleset → Require status checks to
  pass → add `keyfold verify`.

If the repository uses a merge queue, keep `merge_group` in `on:`.
Otherwise the queue waits for a check that never runs.

## Other CI systems

Install the binary, check it, and run the same command:

```sh
VERSION=v0.12.8
ASSET=git-keyfold-linux-amd64
gh release download "$VERSION" --repo OpScaleHub/keyfold -p "$ASSET" -p "$ASSET.sha256"
sha256sum -c "$ASSET.sha256"
gh attestation verify "$ASSET" --repo OpScaleHub/keyfold   # optional without gh
install -m 0755 "$ASSET" /usr/local/bin/git-keyfold
git keyfold verify --since "$BASE_SHA"                     # needs full history
```

Use your CI's variable for the target branch's commit as `BASE_SHA`, for
example `CI_MERGE_REQUEST_DIFF_BASE_SHA` on GitLab.

### Check recipient drift too

If `.keyfold.yml` takes its recipients from a keyring (`recipients:`,
ADR-0008), add a step that fails when the repository key no longer matches
the keyring, for example after someone was added to the keyring but nobody
ran `sync-recipients`:

```yaml
      - run: git keyfold status --check
```

It needs no private key.

## Limits

- The check proves that protected files are *encrypted*. It doesn't prove
  they were encrypted with *your* key. Authenticating that needs the key;
  run plain `git keyfold verify` on a trusted machine for it.
- A check after the fact cannot unpublish anything. If plaintext reached a
  public branch, treat the secret as leaked and rotate it. See
  [disaster recovery](../security/disaster-recovery.md).
