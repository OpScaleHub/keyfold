# Reproducing the study

Run it against an **isolated test cluster first**. The harness only writes to
one host namespace it creates (`kf-study-<run>`), but it reads production
state for its integrity checks and needs cluster-admin to create that
namespace.

## Prerequisites
- A Kubernetes cluster (≥ 1.34 for the Keyfold chart) and a kubeconfig context.
- Workstation: `kubectl`, Helm ≥ 3.12 (tested 3.22.1), `gpg` ≥ 2.2 (tested
  2.4.8), `jq`, `yq` v4 (mikefarah), `openssl`, `bc`, `python3`, `sha256sum`.
- `keyfold` CLI at the version under test (`go build ./cmd/keyfold` at the tag).
- Pull access to `ghcr.io` (Keyfold, vcluster) and to the CoreDNS image.

## Run

```bash
cd docs/research/resilience-recovery/harness
export HOST_CONTEXT=<context> CLUSTER_ID=cluster-x RUN=cx-$(date -u +%Y%m%d%H%M)
export KEYFOLD=/path/to/keyfold           # optional VC_EXTRA_VALUES=values/<file>.yaml
for p in keys data seal baseline vcluster b-install isolation \
         t4 t5 t6 t7 t7cold t8 collect; do ./kfstudy.sh $p || break; done
# review $HOME/.local/share/keyfold-study/runs/$RUN/evidence.jsonl, then:
./kfstudy.sh teardown
```

Every phase can be re-run; `vcluster` resumes into an existing namespace
only if it carries this run's label.

## Outputs
`~/.local/share/keyfold-study/runs/<run>/` (mode 0700):
- `evidence.jsonl`: one JSON object per check: `ts, run, cluster, keyfold,
  test, op, result` plus check-specific fields (digests, timings, conditions).
- `expected.jsonl`: `{case, key, sha256, bytes}` for every test value.
- `ciphertext/`: original and rewrapped GitSecrets (encrypted only).
- `collected/`: controller logs, virtual-cluster events, GitSecret status.
- `host-*.json.digests`: per-object digests of production state. **Keep
  private**: they list production object names.

Plaintext exists only in `plain/` between `data` and `seal`, then is deleted.
Before publishing evidence, scan it for the marker (`KFCANARY-<run>-`) and for
node names, IPs and paths, as done for `evidence/` here.

## Cleanup
`teardown` uninstalls the vcluster, deletes the study namespace after checking
its label, reports cluster-scoped leftovers (including PVs bound to the
namespace), removes every test GNUPGHOME and the vcluster kubeconfig, and runs a
final production comparison. If the StorageClass reclaims with `Retain`, use
`values/cluster-2-vcluster.yaml` (emptyDir) so no volume outlives the run.
