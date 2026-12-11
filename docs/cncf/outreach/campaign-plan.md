# Keyfold outreach plan, December 2026 to March 2027

**Goal:** close the gaps the Sandbox pre-review flagged on
[cncf/sandbox#565](https://github.com/cncf/sandbox/issues/565): community
traction, a single-vendor maintainer base, and no independent adopters.
Everything else on the checklist is done (see [#166](https://github.com/OpScaleHub/keyfold/issues/166)).

Sandbox reviewers don't score marketing. They look for evidence that people
outside the founding organisation use the project and help build it. Each
item below aims at one of those signals, and is listed in order of payoff
per hour of work.

## What the TOC looks at, and what moves it

| Signal | Today | Target by the TOC review | Main lever |
|---|---|---|---|
| Independent adopters in `ADOPTERS.md` | 0 (HVO is maintainer-run) | 2–3 | Direct outreach (track A) |
| Outside contributors with merged PRs | 0 | 3–5 | Good first issues and a call for contributors (track B) |
| Maintainers from other organisations | 1 independent | 2 active | Mentor one repeat contributor to reviewer (track B) |
| Visibility (stars, talks, mentions) | low | a TAG presentation and one talk | Content (track C) |

## Track A: adopters (highest weight)

1. Make a list of 20 teams that have publicly complained about losing their
   Sealed Secrets key or struggling with key rotation (search GitHub issues
   on bitnami-labs/sealed-secrets for "lost key", "backup key", "rotation";
   Reddit r/kubernetes; CNCF Slack).
2. Contact each one personally and offer a 30-minute pairing session to
   migrate one namespace. Don't send a mass email.
3. When someone adopts it, add them to `ADOPTERS.md` with a PR **they**
   open, so their GitHub identity shows the adoption is independent.
4. Turn one adopter into a short case study in `docs/case-studies/`.

## Track B: contributors and maintainers

1. Keep #170, #171 and #172 open as good first issues, and add five more
   small ones with clear acceptance criteria (docs, CLI messages, examples
   for Argo CD and Flux).
2. Post a call for contributors in CNCF Slack and on LinkedIn that links
   to those issues.
3. Answer every new issue and PR within 48 hours, and track it. Reviewers
   check how responsive a project is.
4. Invite a contributor who has made three or more PRs to become a reviewer
   (GOVERNANCE.md describes the path).

## Track C: content and visibility

| When | Item | Where |
|---|---|---|
| Week 1 | 2½-minute intro video ([video-brief.md](video-brief.md)) | README, site, sandbox#565 comment, LinkedIn |
| Week 1 | Post linking the resilience study | LinkedIn, dev.to, r/kubernetes |
| Week 2 | Ask for a TAG Security and Compliance presentation slot (cncf/tag-security issue) | TAG meeting |
| Week 3 | "Sealed Secrets vs SOPS vs Keyfold: what happens when you lose the key" (factual, links to each project) | Blog, CNCF Slack #gitops |
| Week 4 | Merge the cncf/landscape PR (SVG logo) | landscape.cncf.io |
| Month 2 | Submit a talk to KubeCon EU or a local Kubernetes Community Day | CFP |
| Ongoing | A short release post for each minor version | GitHub Discussions, LinkedIn |

## Rules for every public post

- Say "applied to the CNCF Sandbox", never "a CNCF project", until the TOC
  vote and the Contribution Agreement.
- Include the honest limits (a leaked key requires rotating the secret).
  With a security audience, the limits section earns more trust than the
  features.
- Link to evidence (the study, the threat model, the Scorecard), not to
  adjectives.
- When comparing with other projects, stay factual and respectful. Their
  maintainers may also be the people reviewing.

## Weekly check (15 minutes)

Each Monday, add a comment to #166 with the change since last week in
stars, adopters, outside PRs and median first-response time. That keeps
the evidence trail in one place for the TOC.
