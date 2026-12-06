# Keyfold in the secrets ecosystem

This page explains where Keyfold fits among the tools people usually compare
it with, and when another tool is the better choice. Every statement about
another project links to that project's own documentation. If something here
is out of date, please open an issue.

## What Keyfold is, in one paragraph

Keyfold stores Kubernetes secrets **encrypted in Git**, next to the manifests
that use them. Each value is encrypted once with a content key, and that key is
wrapped to **several independent recipients**: cluster controllers, operators
and an offline recovery key ([concepts](concepts.md)). Any one recipient can
decrypt, so losing a cluster or a person's key is a recovery operation, not
data loss. In-cluster, a controller turns a `GitSecret` into a plain
`Secret`. Locally, git hooks block plaintext secrets from being committed or
pushed.

## Comparison

| | Keyfold | [Sealed Secrets](https://github.com/bitnami-labs/sealed-secrets) | [SOPS](https://getsops.io/) | [External Secrets Operator](https://external-secrets.io/) | [Vault](https://developer.hashicorp.com/vault) / [OpenBao](https://openbao.org/) | [git-crypt](https://github.com/AGWA/git-crypt) |
|---|---|---|---|---|---|---|
| Where the source of truth lives | Git (ciphertext) | Git (ciphertext) | Git (ciphertext) | An external secret store | The Vault/OpenBao server | Git (ciphertext) |
| Who can decrypt | Any listed recipient: clusters, people, recovery key | The controller that holds the private key | Anyone with one of the configured keys: KMS, age, PGP; key groups can require several | The operator, using credentials for the external store | Clients authorised by server policy | Holders of the symmetric key or a listed GPG user |
| Encrypting to several clusters | Built in: one object, many recipients | One sealed copy per cluster key, unless you share a key between clusters | Yes, with several keys per file | Not applicable (each cluster reads the store) | Not applicable (each cluster reads the server) | Not Kubernetes-aware |
| Recovery when a cluster is lost | From Git with any remaining recipient key | Needs a backup of the controller's private key ([docs](https://github.com/bitnami-labs/sealed-secrets#how-can-i-do-a-backup-of-my-sealedsecrets)) | From Git with any remaining key | Depends on the external store | Depends on the server's storage and unseal keys | From Git with the key |
| In-cluster component | Controller and a `GitSecret` CRD | Controller and a `SealedSecret` CRD | None of its own. Flux decrypts natively; Argo CD uses plugins such as KSOPS or helm-secrets | Operator and CRDs | Server, plus an injector or CSI driver | None |
| Runtime dependency on an external service | None | None | KMS, if you use cloud KMS keys | Yes, the secret store | Yes, the server | None |
| Dynamic or short-lived secrets | No | No | No | Through the backing store | Yes | No |
| Stops plaintext from being committed | Yes: pre-commit, pre-push and `verify` hooks | No (out of scope) | No (out of scope) | Not applicable | Not applicable | Encrypts matching paths transparently |
| Removing a recipient | Rewrap plus rotating the values. Rewrapping alone is not revocation ([ADR-0004](adr/0004-rewrap-is-not-revocation.md)) | Re-encrypt with a new key | `sops updatekeys` plus rotating the values | Store-side access control | Server-side policy | Re-key and rotate |

All the Git-based tools share the same limit: ciphertext stays in Git history.
After a key is compromised, the only real fix is to rotate the secret values
([threat model](security/threat-model.md)).

## Closest neighbours

- **SOPS** is the closest in data model: encrypted files in Git, several
  keys, any one of which can decrypt. Keyfold differs in two ways:
  - it ships its own controller and CRD, so it needs no GitOps-engine plugin;
  - it binds each value to the object it was sealed for, so ciphertext moved
    into another object fails to decrypt.

  If you already use SOPS with Flux and are happy, there is little reason to
  switch.
- **Sealed Secrets** has the closest workflow: a CRD and a controller. Keyfold
  differs in that one object carries several independent recipients, so
  multi-cluster use and recovery need no backup of a controller key.
- **External Secrets Operator** is complementary, not a competitor. Use it
  when the source of truth is a cloud or enterprise secret store; use Keyfold
  when Git should be the source of truth. Both can run in the same cluster.

## Use cases

- GitOps estates (Argo CD, Flux or plain `kubectl apply`) that want secrets
  reviewed and versioned like any other manifest.
- Several clusters sharing secrets, with a recovery path that doesn't depend
  on any single cluster surviving.
- Teams that want a commit-time guard against pushing plaintext.

## Non-goals

- A runtime secret store, dynamic credentials or leasing: use Vault, OpenBao
  or a cloud secret manager.
- A decrypt API: there is deliberately none
  ([ADR-0005](adr/0005-no-decrypt-endpoint.md)).
- Protecting against a malicious cluster administrator. Anyone who can read
  `Secret`s in a namespace can read the plaintext; see
  [SECURITY.md](../SECURITY.md).

## Integration opportunities

These are not built yet; they are noted here to invite discussion:
- Argo CD and Flux need no integration, because `GitSecret` is an ordinary
  resource. Health checks for `GitSecret` status could still be contributed:
  an Argo CD custom health check is documented in
  [guides/argo-cd.md](guides/argo-cd.md).

- External Secrets Operator could read Keyfold-sealed data as a provider.
- age recipients alongside GPG.
