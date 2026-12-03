# ADR-0008 — The git plugin can take its recipients from the keyring file

- Status: **Accepted and implemented** (2026-12-03). Step 1, strict config parsing, shipped in v0.12.5; step 2, `recipients:` and `sync-recipients`, shipped in v0.12.6 (#178).

## Context

keyfold has two encryption paths, and each has its own recipient list:

- a `GitSecret` is wrapped to the recipients chosen at sealing time,
  usually from a [keyring file](../architecture/keyring.md) with roles
  (`controller`, `human`, `recovery`, `deprecated`) and embedded public
  keys;
- the git plugin's repository key (`key_backend: gpg`) is wrapped to
  `gpg_recipients` in `.keyfold.yml`, which `adduser` and `removeuser`
  maintain.

The HVO adoption (see the [case study](../case-studies/hvo.md)) keeps
both lists by hand. Every person who joins or leaves must be changed in
two places. Missing one is silent: someone keeps the ability to read the
repository's sealing inputs after leaving, or the recovery key cannot
open them.

## Decision

`.keyfold.yml` may reference a keyring file and a role selector instead of
listing fingerprints:

```yaml
key_backend: gpg
recipients:
  keyring: clusters/prod/keyring.yaml   # repo-relative path
  roles: [human, recovery]              # default: [human, recovery]
```

1. **One source of truth.** The keyring decides: the entries whose role
   is selected (an entry without a role counts as `human`).
   `gpg_recipients` stays in the config as the **record of who the key is
   currently wrapped to**. `sync-recipients` rewrites it, so every change
   of who can read shows up in the commit diff. A global config must not
   add `gpg_recipients` to a repository that uses `recipients`.
   (Implementation note: an earlier draft made the two keys mutually
   exclusive. Keeping `gpg_recipients` as the record turned out simpler
   for drift detection and rotation, and fully backward compatible.)
2. **The controller does not wrap the repository key by default.** The
   repository key protects sealing *inputs*, which no cluster needs. HVO
   deliberately excludes it. Selecting `controller` is allowed.
3. **`deprecated` is never selected,** matching how sealing treats it.
4. **Rewrap is explicit.** When the keyring changes, nothing is rewrapped
   automatically:
   - `git keyfold status` reports drift: recipients the key is wrapped to
     that the keyring no longer selects, and the reverse;
   - a new `git keyfold sync-recipients` rewraps the repository key to
     match. Like `adduser`, it needs a current recipient's private key.

   Removing someone this way is still not revocation (ADR-0004): rotate
   the repository key with `rotate-keys` if they may have kept it.
5. **Public keys come from the keyring.** The keyring's embedded
   `publicKey` is used, checked against its fingerprint as sealing does,
   so `sync-recipients` doesn't need everyone's key in the local GPG
   keyring.
6. **`verify` and the hooks are unaffected.** They never read recipients.

## Consequences

- Onboarding and offboarding become one keyring edit, then
  `sync-recipients` and the usual `GitSecret` rewrap.
- The keyring file becomes security-relevant for the repository key too.
  Changes to it need the same review as `.keyfold.yml`. The CI check in
  [ci-verify](../guides/ci-verify.md) doesn't police recipients;
  CODEOWNERS on the keyring path should.
- Backward compatible: existing configs keep working unchanged, and
  `recipients` is opt-in.
- **Risk with older binaries.** Config parsing ignores unknown keys
  today, so an older `git-keyfold` would read a `recipients:`-only config
  as having no recipients, without warning. So the work ships in two
  releases:
  - first, unknown keys in `.keyfold.yml` become an error;
  - then, at least one release later, `recipients` itself.

  The release notes name the minimum version for repositories that
  adopt `recipients`.

## Alternatives considered

- **Generate `gpg_recipients` from the keyring with a script.** No code
  change, but drift stays invisible until someone runs the script.
- **Wrap the repository key to the controller as well, and drop the
  separate list.** This gives the cluster a key it never needs, and
  widens what a compromised controller exposes.
- **Make `GitSecret` sealing read `.keyfold.yml`.** This reverses the
  dependency: the keyring is the richer format (roles and public keys) and
  is already used by the CLI, the console and the webhook's
  required-recipients checks.

## Open questions

- A keyring by URL (as `--keyring` allows) or repo-relative paths only?
  Proposed: paths only, so the policy is reviewable in the same commit.
- Should `sync-recipients` run in `post-merge` when the keyring changes?
  Proposed: no. Report drift in `status` and in the hooks' output, but
  rewrap only by hand.
