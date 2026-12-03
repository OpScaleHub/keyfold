# A tour of the code

A map from Keyfold's concepts to the packages that implement them, for a first
contribution. Read [concepts](../concepts.md) first: the terms used here are
defined there.

## Binaries (`cmd/`)

Each `main.go` only parses flags, maps errors to exit codes and formats
output. The behaviour lives in `internal/` and `crypto/`.

| Binary | What it is | Main logic |
|---|---|---|
| `cmd/keyfold` | Seals plaintext into a `GitSecret` manifest; rewrap and recipient operations | `internal/sealer` |
| `cmd/keyfold-controller` | The in-cluster controller and admission webhook | `internal/controller`, `internal/webhook`, `internal/metricsauth` |
| `cmd/git-keyfold` | The `git keyfold` plugin: transparent file encryption and the pre-commit, pre-push and `verify` hooks | `internal/cli`, `internal/gitutil`, `internal/config` |
| `cmd/kubectl-keyfold` | A kubectl plugin for per-key ciphertext in `Secret` manifests | `internal/cli`, `internal/sealer` |

## Libraries

| Package | Responsibility | Touch with care |
|---|---|---|
| `crypto/` | AEAD ciphers and the versioned envelope format | **Yes**: crypto core ([ADR-0003](../adr/0003-multi-recipient-envelope.md)) |
| `internal/sealer` | Wraps a content key to N recipients; seals values bound to namespace/name/key; opens them again. Free of controller-runtime, so the CLI and the controller share it | **Yes**: crypto core |
| `keybackend/` | Resolves the symmetric repository key for `git keyfold` from a pluggable backend (GPG, file, environment) | **Yes**: key handling |
| `internal/gpgutil` | Wrapper around the `gpg` binary: list keys, wrap/unwrap | **Yes**: crypto core |
| `api/v1alpha1` | The `GitSecret` CRD types. After changing them, regenerate deepcopy (see [CONTRIBUTING](../../CONTRIBUTING.md#crd-changes)) | API compatibility ([UPGRADING](../../UPGRADING.md)) |
| `internal/controller` | Reconciles a `GitSecret` into a `Secret`: owner references, self-heal, status | |
| `internal/webhook` | Validating admission: rejects objects whose recipients don't verify, and enforces policy | |
| `internal/metricsauth` | Guards `/metrics` with TokenReview and SubjectAccessReview | |
| `internal/cli` | Every `git keyfold` subcommand and hook entry point | Hooks are a security boundary: see the [threat model](../security/threat-model.md) |
| `internal/gitutil` | Small wrappers around `git` subcommands, always with literal pathspecs | |
| `internal/config` | Loads and validates `.keyfold.yml` and its pattern matching | |

The "crypto core" packages need the extra review described in
[GOVERNANCE.md](../../GOVERNANCE.md#decision-making).

## Tests

- Unit and integration tests sit next to the code (`go test ./...`). They run
  real `git` and `gpg` against temporary repositories instead of mocking them.
- Fuzz targets are in `*/fuzz_test.go`; see
  [CONTRIBUTING](../../CONTRIBUTING.md#fuzzing).
- End-to-end: `test/e2e/e2e.sh` on a kind cluster. It wraps
  `examples/kubernetes/demo.sh` and then tests webhook denials, self-heal,
  ciphertext binding, recovery and metrics auth.

## Good places to start

Issues labelled
[`good first issue`](https://github.com/OpScaleHub/keyfold/labels/good%20first%20issue)
come with enough context to begin. Docs fixes and new tests are always
welcome, and don't need an issue first.
