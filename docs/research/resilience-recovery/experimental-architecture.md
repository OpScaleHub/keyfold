# Experimental architecture

Figures: [diagrams/README.md](diagrams/README.md) (1: topology, 2: envelope,
3: recovery workflow, 4: retirement, 5: cluster separation).

## Ownership and watch scope

| Component | API server | Watches | Key | Owned by |
|---|---|---|---|---|
| Controller A (production) | host | all namespaces | production key Secret | existing GitOps; untouched |
| Controller B | virtual | `study` only (namespaced Role) | B only | harness, per run |
| Controller B″ | virtual | `study-retire` only, own namespace (own lease) | B″ only | harness, T8 |
| Test GitSecrets / Secrets | virtual | — | — | B or B″ (ownerReference) |
| Study namespace `kf-study-<run>` | host | — | holds vcluster + synced pod copies | harness (label `keyfold-study=<run>`) |

## Expected reconciliation
A never sees a test object (different API server). B and B″ have disjoint
scopes and separate leases. Test Secrets are owned by their GitSecret and are
garbage-collected with it.

## Security boundaries
- Test keys: generated per run in separate GNUPGHOMEs (0700); the operator
  keyring holds A′ (the original identity) plus public keys only; B's secret
  key goes only into B's Secret in the virtual cluster.
- vcluster copies Secrets mounted by synced pods (B's key) into the host study
  namespace for the run's duration.
- No production key, Secret value or kubeconfig is read or stored.

## Data lifecycle
generate → digest → seal → delete plaintext → rewrap → apply → recover →
compare digests → teardown (namespace, keys, kubeconfig) → final integrity check.

Cleanup and rollback: [backup-and-rollback.md](backup-and-rollback.md),
[reproducibility.md](reproducibility.md#cleanup).
