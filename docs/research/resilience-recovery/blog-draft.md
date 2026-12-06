---
title: "Proving Recoverability: An End-to-End Resilience Study of Keyfold's Multi-Recipient Encryption Architecture"
status: DRAFT, not published. Needs maintainer review (Gate 5).
---

# Proving Recoverability: An End-to-End Resilience Study of Keyfold's Multi-Recipient Encryption Architecture

Encrypted secrets in Git are only as safe as your ability to decrypt them
later. If the one controller that holds the key disappears, a perfect
encryption scheme becomes a perfect data-loss scheme. Keyfold is built around
the opposite promise: **the encrypted repository plus any one authorized
recipient key is enough to recover every secret.** We wanted to see that
promise hold on real clusters, not just in unit tests.

## What Keyfold does, briefly

Each `GitSecret` encrypts its values with one random content key
(XChaCha20-Poly1305, with the namespace, name and key name as associated data).
That content key is then encrypted with OpenPGP to *every* recipient: the
in-cluster controller, humans, and an offline recovery key. Anyone on the list
can decrypt; adding or removing someone only re-wraps that small key blob.

## The question

Can a **second, independently provisioned controller** (call it B) recover
Secrets without ever touching the original controller's private key? And does
that survive restarts, a reinstall, and the retirement of the old key?

## How we tested it

- **Two clusters, kept apart.** Both are real, in-use k0s clusters running
  Keyfold v0.12.13. Each run had its own keys and data, and nothing was shared.
- **No production keys.** The original controller in the experiment (A′) was a
  disposable test identity. The clusters' real controllers and keys were never
  used, and we compared hashes of every production object before and after.
- **An isolated control plane.** Keyfold controllers pick work by namespace,
  and the production controllers watch every namespace. A second controller on
  the same API server would have seen the same test objects, and the two would
  have overwritten each other's status. So B ran inside a
  [vcluster](https://www.vcluster.com) (Apache-2.0), with its own API server,
  in one disposable namespace, its pods on the real nodes.
- **Checksums, not eyeballs.** Before sealing, every test value was hashed
  (SHA-256). After recovery, the controller-written Secret was hashed again.
  Plaintext never appeared in logs or evidence, which we checked with a
  per-run marker string.
- **Predefined pass criteria.** Hypotheses and pass criteria were written
  before the first test. Every deviation was appended, not edited in.

## What we found

**Recovery works.** B recovered all seven test cases in both clusters, and
every value matched exactly. The cases included 4 KiB of random binary, an
empty value, Persian/CJK/emoji text with control characters, a five-key
Secret, a four-recipient object and a ~512 KiB payload.

**It survives restarts and reinstalls.** We uninstalled B, deleted every
Secret it had written, and reinstalled it with the same key. It rebuilt all of
them from ciphertext in 23 s (Cluster 1) and 55 s (Cluster 2, including image
pulls over a slow link).

**Rewrap really is cheap.** In 20 rewraps, the encrypted values were
byte-identical before and after; only the wrapped key changed.

**Retirement is not revocation, as designed.** After removing the old key A″
and destroying it, B″ still recovered. But *before* we destroyed it, A″ could
still decrypt a copy of the object made before its removal. That is how
envelope encryption works, and Keyfold's
[ADR-0004](../../adr/0004-rewrap-is-not-revocation.md) says so. To cut a key
off from past copies, run `keyfold rekey`, which we confirmed changes the
encrypted values.

**It fails closed.** A flipped byte, an object not wrapped to the controller,
an object copied under a new name, a garbage key and a missing key all left
no partial Secret. The object reported `Ready=False` with a clear reason, and
recovered once corrected. While the controller was down, existing Secrets
kept serving: availability and recoverability are different properties.

## What we did not prove

- That two controllers can share one API server. They can't safely, unless
  their namespaces are disjoint.
- That you can swap out a live production controller. We used disposable keys.
- Anything about losing the ciphertext itself. Mirror your Git repository.
- Results for other Kubernetes distributions or Keyfold versions.

## Small things we noticed

None affects confidentiality:

- **One controller per cluster** is the supported model. Two Keyfold releases
  in the *same* namespace share a leader lease, so the second just stands by.
  Our test put its second controller in its own namespace.
- **Restart pause:** a restarted controller waits about 15 s for its own old
  lease to expire.
- **Large objects:** GitSecrets over 256 KiB need server-side apply.
- **CLI:** `keyfold unseal` treats `/dev/null` as a terminal and refuses.
- **Key rotation:** replacing a controller's key needs a restart.

We will pick these up as small, separate changes.

## Reproduce it

The harness, test definitions, sanitized evidence and every deviation are in
[`docs/research/resilience-recovery/`](README.md). Run it against a test
cluster first.

*This study was run by Keyfold's maintainers. It is not an independent audit
or a certification.*
