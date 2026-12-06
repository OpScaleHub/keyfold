# Adopters

Organisations and projects that use Keyfold. Listing is voluntary. It helps
other people judge whether Keyfold fits their setup, and helps the project
show that it is used in practice.

To add yourself, open a pull request that adds a row. Say how you use Keyfold
(the CLI and Git hooks, the `GitSecret` controller, or both) and, if you can,
since when and roughly at what scale.

| Organisation | How Keyfold is used | Since | Contact |
|---|---|---|---|
| HVO (maintainer-operated, see the [case study](docs/case-studies/hvo.md)) | `GitSecret` controller and admission webhook via Argo CD; `keyfold` CLI with a role keyring (controller, person, offline recovery); git hooks on the GitOps repository. HVO's `hvo seal` produces `GitSecret`s for tenant apps. 1 cluster, 16 `GitSecret`s, 8 namespaces | 2026-11 | [@AliRezaTaleghani](https://github.com/AliRezaTaleghani) |
