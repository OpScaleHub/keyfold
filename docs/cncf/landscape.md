# Cloud Native Landscape entry

The entry for [cncf/landscape](https://github.com/cncf/landscape), ready for
when the project is listed.

## When

The landscape lists open-source projects that generally have at least 300
GitHub stars, and lists CNCF projects when they are accepted. Keyfold is
below that threshold, so the Sandbox application answers the "Landscape"
field with "not listed yet"; this entry is added on acceptance, or earlier
once the project passes the threshold.

## Where

*Provisioning → Security & Compliance*, next to the other tools that keep
secrets for Kubernetes. TAG: `security-and-compliance`.

## Logo

[`docs/assets/brand/keyfold-stacked.svg`](../assets/brand/keyfold-stacked.svg):
the mark above the name, on a transparent background, with the text
converted to outlines. This follows the landscape's rules (the name in
English, no reversed or dark-background logo, stacked rather than
horizontal). Copy it to `hosted_logos/keyfold.svg` in the landscape
repository.

The same folder has a [horizontal](../assets/brand/keyfold-horizontal.svg)
logo, a [version for dark backgrounds](../assets/brand/keyfold-horizontal-white.svg)
and an [icon](../assets/brand/keyfold-icon.svg). The letters are drawn from
P052 Bold (URW base-35 fonts), a Palatino-style face that matches the
site's headings.

## `landscape.yml` item

```yaml
- item:
  name: Keyfold
  homepage_url: https://keyfold.opscale.ir
  logo: keyfold.svg
  repo_url: https://github.com/OpScaleHub/keyfold
  crunchbase: <the organisation that controls the project>
  description: >-
    Kubernetes secrets kept in Git, encrypted to several independent keys,
    so losing a cluster or a key is recoverable.
  extra:
    artifacthub_url: https://artifacthub.io/packages/helm/keyfold/keyfold
    blog_url: https://keyfold.opscale.ir/blog/
    tag: security-and-compliance
```

`crunchbase` is the organisation that controls the software, normally the
trademark owner. After acceptance that is the CNCF, and the landscape team
fills it in.
