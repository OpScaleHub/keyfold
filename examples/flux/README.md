# Example: Keyfold with Flux

This example proves the claim in [docs/ecosystem.md](../../docs/ecosystem.md)
that a `GitSecret` is an ordinary resource for GitOps engines: Flux applies
it like any other manifest, and the Keyfold controller — not Flux — does the
decryption. Flux's own SOPS decryption (`spec.sops`) is **not involved** and
is not configured anywhere in this example.

## Layout

```text
examples/flux/
├── README.md            # this file
├── cluster/             # the cluster-side Flux resources
│   ├── kustomization.yaml   # Flux Kustomization reconciling the GitSecret
│   └── gitsecret.yaml       # a sealed GitSecret (throwaway example identities)
```

## Prerequisites

- a cluster with Flux bootstrapped (`flux bootstrap`) — or point
  `flux-reconcile` at an existing install
- the Keyfold controller installed by Flux itself, via the chart's OCI
  repository: `oci://ghcr.io/opscalehub/charts/keyfold`
- `kubectl` and the `flux` CLI

## 1. Let Flux install the Keyfold controller

```bash
flux create helmrelease keyfold \
  --namespace keyfold-system \
  --create-container \
  --source=HelmRepository/keyfold \
  --chart keyfold \
  --chart-version 0.1.0
```

In a GitOps repo you would instead commit a `HelmRelease` + `HelmRepository`
pair like:

```yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: HelmRepository
metadata:
  name: keyfold
  namespace: keyfold-system
spec:
  type: oci
  url: oci://ghcr.io/opscalehub/charts
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata:
  name: keyfold
  namespace: keyfold-system
spec:
  interval: 10m
  chart:
    spec:
      chart: keyfold
      version: "0.1.0"
      sourceRef:
        kind: HelmRepository
        name: keyfold
  values:
    gpgPrivateKey:
      existingSecret: keyfold-gpg   # controller's private key, created out-of-band
```

## 2. Seal a secret with the `keyfold` CLI

Seal exactly as in the [Kubernetes quickstart](../../docs/getting-started/quickstart.md)
— Flux changes nothing about sealing:

```bash
keyfold seal --namespace demo --name demo-credentials examples/flux/cluster/gitsecret.yaml
```

The `GitSecret` in `cluster/gitsecret.yaml` is sealed to three throwaway
identities (`controller@example.invalid`, `recovery@example.invalid`,
`operator@example.invalid`) — fingerprints and ciphertext are examples
only; regenerate them with your own keys before applying anything.

## 3. Let Flux reconcile it

Commit `examples/flux/cluster/` to the repo your Flux `Kustomization`
watches (or run `flux create kustomization` against this directory), then:

```bash
flux reconcile kustomization keyfold-demo --with-source
kubectl -n demo get gitsecret
```

Expected output once the controller has reconciled:

```text
NAME                 READY   KEYS   RECIPIENTS   AGE
demo-credentials     True    2      3            10s
```

## What Flux does and does not do here

- Flux **delivers** the `GitSecret` (like `kubectl apply` would).
- The Keyfold controller **decrypts** it into a plain `Secret`, using the
  controller's GPG private key (`gpgPrivateKey.existingSecret`).
- Flux's SOPS decryption is not used: there is no `spec.sops` on any
  Kustomization in this example, and there is nothing to configure.
