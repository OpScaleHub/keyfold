# Keyfold data formats

This is the contract for anything that produces or reads Keyfold ciphertext
without using Keyfold's own code: a sealer in a browser, a service in
another language, or an independent audit. Keyfold keeps every format here
readable across releases. A change to a format is a new version, with the
old one still opened.

**Conformance vectors:**
[`spec/vectors/envelope-v1.json`](../../spec/vectors/envelope-v1.json). A
conforming **sealer** reproduces each `envelope_b64` exactly from its
inputs (key, nonce, AAD, plaintext). A conforming **opener** returns the
plaintext for every vector and fails for every entry under `invalid`.
Keyfold's own test suite checks the same file (`crypto/vectors_test.go`),
so a change to Keyfold that breaks them fails Keyfold's CI first. Pin the
file at a release tag in your tests:

```
https://raw.githubusercontent.com/OpScaleHub/keyfold/<tag>/spec/vectors/envelope-v1.json
```

## 1. Envelope

Every encrypted value or file is one envelope:

| Bytes | Field |
|---|---|
| 4 | magic `RENC` (`52 45 4E 43`) |
| 1 | version: `1` or `2` |
| 1 | `n`, length of the cipher name |
| n | cipher name, ASCII: `xchacha20poly1305` (default) or `aes256gcm` |
| 24 or 12 | nonce: 24 bytes for XChaCha20-Poly1305, 12 for AES-256-GCM; random per envelope |
| rest | AEAD ciphertext followed by the 16-byte tag |

- **Key:** 32 bytes, used directly as the AEAD key.
- **AEAD associated data:**
  - **v1:** the caller's AAD (below), exactly.
  - **v2:** the header (magic, version, name length and name, *not* the
    nonce), followed by the caller's AAD. Rewriting any header byte then
    fails authentication.
- **Nonces must never repeat under one key.** Generate them from a CSPRNG.
- An opener reads the version and cipher from the header. An unknown
  version, an unknown cipher or a failed tag is an error. Never fall back
  to plaintext.

## 2. GitSecret (`keyfold.opscalehub.io/v1alpha1`)

What the controller decrypts, and what `keyfold seal` and browser sealers
produce:

```yaml
apiVersion: keyfold.opscalehub.io/v1alpha1
kind: GitSecret
metadata:
  name: shop-config
  namespace: team-demo-prod
  annotations:   # optional
    keyfold.opscalehub.io/recipient-roles: "<FPR>:controller,<FPR>:recovery"
spec:
  encryptedKey: |
    -----BEGIN PGP MESSAGE-----
    ...
  recipients: [<FPR>, ...]
  encryptedData:
    DB_PASSWORD: <base64 of an envelope>
```

- **Content key:** 32 random bytes, one per object, never reused.
- **`encryptedKey`:** the raw 32-byte content key as an ASCII-armored
  OpenPGP message, with one public-key-encrypted session key packet per
  recipient. Any conforming OpenPGP implementation works; Keyfold uses
  GnuPG, and browser sealers commonly use OpenPGP.js.
- **`recipients`:** the recipients' full fingerprints (40 hex characters,
  or 64 for v5/v6 keys), upper-case and sorted. The admission webhook
  rejects an object whose count differs from the number of session-key
  packets in `encryptedKey`.
- **`encryptedData`:** one entry per target Secret key. Keys match
  `[-._a-zA-Z0-9]+`. Each value is standard base64 (with padding) of a
  **v1** envelope:
  - sealed with the content key;
  - AAD = `<namespace>/<name>/<key>`, UTF-8: the object's
    `metadata.namespace`, `metadata.name` and the data key.

  A value copied to another object, namespace or key fails
  authentication. So the namespace must be known at sealing time, and
  `metadata.namespace` must not change afterwards.
- **Recipient roles** (optional annotation): `fingerprint:role` pairs,
  comma-separated. Roles are `human`, `controller`, `recovery` and
  `deprecated`. Tooling uses them; they don't affect decryption.
- **Limits:** at most 1 MiB of key plus value bytes in total, as for any
  Kubernetes Secret.

Rewrapping (adding or removing a recipient) replaces `encryptedKey` and
`recipients` only. `encryptedData` stays byte-identical.

## 3. Git plugin formats (`git-keyfold`)

These are produced and read only by `git-keyfold`. They are documented for
audit, not as an interchange format.

- **Whole files** matched by `patterns`. The file's entire committed
  content is one envelope, sealed with the repository key
  (`key_source`):
  - with `repo_id` in `.keyfold.yml`: a **v2** envelope, AAD =
    `<repo_id>` + `0x1F` + `<repo-relative path>`;
  - without `repo_id`: a **v1** envelope, AAD = the repo-relative path.
- **Values in Kubernetes Secret manifests** (`k8s_secret_paths`): each
  `stringData` value becomes `repo-enc:v1:` plus the base64 of a v1
  envelope. The AAD is these six fields joined with `0x00`: path, key,
  apiVersion, kind, metadata.name and metadata.namespace.
- **Repository key** with `key_backend: gpg`: the 32-byte key as an
  armored OpenPGP message to `gpg_recipients`.

## Versioning

- New envelope versions or ciphers are added alongside the existing ones,
  never instead of them. v1 and v2 stay readable.
- The GitSecret API is `v1alpha1`. Its compatibility rules are in
  [UPGRADING.md](../../UPGRADING.md#the-gitsecret-api).
- New vectors may be added to the file; existing ones never change.
