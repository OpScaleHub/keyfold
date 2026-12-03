# Governance

Keyfold is maintainer-led. Today that means **one maintainer**
([MAINTAINERS.md](MAINTAINERS.md)), who makes day-to-day decisions. This
document describes how the project actually runs, plus the rules that apply
as soon as there is more than one maintainer. Those rules are written down
in advance so they don't have to be invented under pressure. Spreading
maintainership beyond one person and one organisation is an explicit goal
(#161).

## Roles

- **Maintainers** — have commit access, review and merge PRs, cut releases,
  and triage security reports (see [SECURITY.md](SECURITY.md)). The current
  maintainers are listed in [MAINTAINERS.md](MAINTAINERS.md).
- **Reviewers**: contributors trusted to review pull requests in one or
  more areas. Their approval counts toward the review requirement, but they
  cannot merge. Listed in [MAINTAINERS.md](MAINTAINERS.md) once someone
  takes the role.
- **Contributors**: anyone who opens an issue or PR. Contributing needs no
  membership step; see [CONTRIBUTING.md](CONTRIBUTING.md).

## Decision-making

- Routine changes (bug fixes, docs, dependency bumps, most features) are
  decided by normal PR review: one maintainer approval is sufficient to
  merge, absent an objection from another maintainer.
- Changes to the security model, the `GitSecret` CRD's API surface, or the
  crypto core (`crypto/`, `internal/gpgutil`, `internal/sealer`) require
  explicit sign-off from a maintainer with security context on the change,
  and should reference the relevant section of the [threat
  model](docs/security/threat-model.md).
- API compatibility for the `GitSecret` CRD follows the additive-only policy
  in [UPGRADING.md](UPGRADING.md); a maintainer proposing a breaking change
  must get agreement from all active maintainers first.
- Disagreements that can't be resolved in PR review are discussed in a
  GitHub issue and decided by simple majority of active maintainers. In
  practice, with the current maintainer count, this hasn't been needed yet —
  this section exists so the process is defined before it's needed under
  pressure.

## Single-maintainer period

While there is one maintainer:
- the maintainer may merge their own pull requests once CI passes;
- changes to the crypto core or the security model are described in the PR
  and checked against the threat model;
- outside review is asked for wherever possible.

This is the main governance weakness today, and it is stated here rather than
hidden. As soon as there are two maintainers, every change to `main` needs an
approving review from someone other than its author.

## Becoming a reviewer or maintainer

The ladder is **contributor → reviewer → maintainer**. There is no fixed
tenure requirement.

- **Reviewer**: several merged contributions or good-quality reviews in an
  area, and the wish to keep reviewing there. Any maintainer can propose
  someone; the person is added if no maintainer objects within a week.
- **Maintainer**: sustained reviewing and contribution across releases,
  familiarity with the threat model, and willingness to share release and
  security-response duty. An existing maintainer proposes the person in a
  public issue or PR to MAINTAINERS.md. The change takes effect after two
  weeks unless a maintainer objects, in which case it is decided as above.
  Maintainers from organisations other than OpScaleHub are actively wanted.

## Stepping down and removal

A maintainer or reviewer can step down at any time by opening a PR that moves
them to *Emeritus* in MAINTAINERS.md. Someone inactive for 12 months is asked
whether they want to stay, and moved to Emeritus if they don't answer within a
month. Removal for other reasons, such as a Code of Conduct violation, needs
a majority of the other active maintainers.

## Communication

- **Issues**: bugs and concrete feature proposals ([templates](.github/ISSUE_TEMPLATE)).
- **[GitHub Discussions](https://github.com/OpScaleHub/keyfold/discussions)**:
  questions, adopter feedback, ideas that aren't ready to be issues.
- **Security reports**: privately, never in public issues; see
  [SECURITY.md](SECURITY.md).
- Decisions are recorded in public: in PRs, issues, and
  [ADRs](docs/adr/) for design decisions.

## Releases

Releases are cut by a maintainer following
[docs/maintainers/releasing.md](docs/maintainers/releasing.md). The versioning
and support policy is in [RELEASES.md](RELEASES.md).

## Project lifecycle

This project is pre-1.0 for the CRD/controller surface specifically (see
[UPGRADING.md](UPGRADING.md) for what "1.0" will mean for API stability). The
CLI and git-hooks surface is pre-1.0 too, but changes rarely. It is used in
production by the maintainer, and [RELEASES.md](RELEASES.md) has each
component's maturity. The
[roadmap](ROADMAP.md) sets the direction toward 1.0, with an exit criterion
per milestone; individual items are still scheduled by demonstrated need
(see [CONTRIBUTING.md](CONTRIBUTING.md) for how proposals get scoped).

## Code of conduct

Governed by the [CNCF Code of Conduct v2.0](CODE_OF_CONDUCT.md). Reports go
through the process described there.
