# Cutting a release

Release steps were previously known only to the maintainer. They are written
down here so that any maintainer can cut a release. The policy (what goes in
a patch or a minor release, and what is supported) is in
[RELEASES.md](../../RELEASES.md).

## What the automation does

Pushing a tag `vX.Y.Z` runs [release.yml](../../.github/workflows/release.yml),
which:

1. creates the GitHub release once, with the CHANGELOG's *Unreleased* section as its notes;
2. builds the CLIs (linux, darwin, windows) and the controller binary;
3. attaches `.sha256` checksums, SLSA provenance (also as
   `provenance-*.sigstore.json` bundles) and an SPDX SBOM;
4. builds the multi-arch controller image, signs it with keyless cosign and
   attaches provenance and SBOM attestations;
5. packages the Helm chart at the tag's version (`Chart.yaml`'s version is a
   placeholder), pushes it to GHCR as OCI, and signs it.

No secrets beyond the workflow's own `GITHUB_TOKEN` and OIDC identity are
involved. There is no long-lived signing key to hand over.

## Steps

1. Make sure `main` is green and every PR meant for the release is merged.
   Each PR adds its own entries under *Unreleased* in the CHANGELOG, plus
   [UPGRADING.md](../../UPGRADING.md) steps for anything breaking, so the
   release needs no PR of its own.
2. Tag `main` and push:
   ```bash
   git checkout main && git pull
   git tag -s vX.Y.Z -m "vX.Y.Z"
   git tag -v vX.Y.Z
   git push origin vX.Y.Z
   ```
   Sign the tag with your GPG key (`-s`), the same key that signs your
   commits, so anyone can check who cut the release. Upload the public key
   to your GitHub account so the tag shows as Verified.
   The workflow uses the *Unreleased* section, as it is at the tag, for the
   GitHub release notes.
3. The next PR that touches the CHANGELOG renames that section to
   `## vX.Y.Z — YYYY-MM-DD` and opens a new, empty *Unreleased* above it.
4. When the workflow finishes, check the release:
   ```bash
   gh release view vX.Y.Z
   gh release download vX.Y.Z -p 'keyfold-linux-amd64*' -p 'provenance-linux-amd64.sigstore.json'
   gh attestation verify keyfold-linux-amd64 --repo OpScaleHub/keyfold
   cosign verify ghcr.io/opscalehub/keyfold-controller:vX.Y.Z \
     --certificate-identity-regexp 'https://github.com/OpScaleHub/keyfold/' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   ```
5. Close or comment on the issues the release ships. Post release notes or a
   blog entry for anything notable.

## If something fails

- Re-running the failed job is safe. Release creation is idempotent and
  uploads overwrite.
- Never move or reuse a published tag. Fix forward with a new patch version,
  and edit the old release's notes to point at it.
