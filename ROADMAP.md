# Roadmap

This roadmap is a direction, not a commitment to dates. Work is scheduled
by demonstrated need: issues and pull requests are where items get scoped,
and anything here can move. Each milestone has an exit criterion, so "done"
is checkable.

## Now: post-audit hardening (v0.11.1 – v0.12.x) ✔

An independent review of v0.11.0 was remediated across v0.11.1, v0.12.0 and
v0.12.1 (see the [CHANGELOG](CHANGELOG.md) and the
[blog post](https://keyfold.opscale.ir/blog/v0-12-security-hardening.html)).
Releases ship with SLSA provenance, cosign-signed images and chart, and an
SPDX SBOM.

## Next: project readiness (v0.13)

- ✔ OpenSSF Scorecard, CodeQL and weekly fuzzing running on the default
  branch, with Scorecard findings triaged (Scorecard 8.2).
- ✔ An [OpenSSF Best Practices](https://www.bestpractices.dev/) badge at the
  "passing" level.
- ✔ DCO sign-off enforced on pull requests.
- More maintainers, ideally from more than one organisation. Three since
  December 2026, one independent; their review activity should grow.
- A published list of adopters ([ADOPTERS.md](ADOPTERS.md)).

**Exit:** Scorecard ≥ 7, the Best Practices badge, and at least two active
maintainers.

## Then: API stability (v0.14 – v0.x)

- Close the "known open items" in the
  [threat model](docs/security/threat-model.md#6-known-open-items) that are
  in scope, or record why they stay open.
- Promote `GitSecret` from `v1alpha1` to `v1beta1` with a conversion webhook,
  following the compatibility policy in [UPGRADING.md](UPGRADING.md).
- Freeze the envelope format and the CLI's machine-readable output. The
  format is specified, with conformance vectors, since v0.12.7
  ([format.md](docs/reference/format.md)).
- ✔ Check each wrapped recipient against a recipient keyring in the
  admission webhook (threat T11, `webhook.recipientKeyring`), so namespace
  recipient policy ([ADR-0009](docs/adr/0009-multi-tenant-clusters.md))
  holds against a deliberate key substitution. Next: consider making it
  the default.

**Exit:** `v1beta1` served and stored; no breaking change to the envelope
format for two minor releases.

## 1.0

- A **second full external security audit** of the code as it will ship
  (scope: [docs/security/audit-scope.md](docs/security/audit-scope.md)),
  with every finding fixed or accepted in writing before the tag.
- `GitSecret` `v1` with the compatibility guarantee described in
  [UPGRADING.md](UPGRADING.md).
- Documented production use by at least one adopter outside the maintainers'
  organisation.

## CNCF

The project intends to apply to the CNCF Sandbox once the "project
readiness" milestone is met. The working draft of the application is in
[docs/cncf/sandbox-application.md](docs/cncf/sandbox-application.md).

## Not planned

- A hosted secret store, or a Vault replacement: see the threat model's
  [non-goals](docs/security/threat-model.md#5-non-goals).
- Defending against a malicious cluster administrator.
