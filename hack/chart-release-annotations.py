#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Add the version-specific Artifact Hub annotations to Chart.yaml.

Usage: chart-release-annotations.py <Chart.yaml> <CHANGELOG.md> <vX.Y.Z> <image-repo>

- artifacthub.io/images: the controller image for this version, so
  Artifact Hub lists and scans it.
- artifacthub.io/changes: this release's changelog entries (the
  "## Unreleased" section at tag time, else "## vX.Y.Z"), one per
  top-level bullet, typed from its "### Added/Changed/Fixed/..." heading.

Chart.yaml must end with its annotations block; the new keys are appended
to it. Standard library only, so it runs on a bare CI runner.
"""
import re
import sys

KINDS = {"added": "added", "changed": "changed", "deprecated": "deprecated",
         "removed": "removed", "fixed": "fixed", "security": "security"}


def section(changelog: str, version: str) -> list[str]:
    lines = changelog.splitlines()
    for head in ("## Unreleased", f"## {version}"):
        for i, line in enumerate(lines):
            if line.strip() == head or line.startswith(head + " "):
                out = []
                for l in lines[i + 1:]:
                    if l.startswith("## "):
                        break
                    out.append(l)
                if any(l.startswith("- ") for l in out):
                    return out
    return []


def entries(lines: list[str]) -> list[tuple[str, str]]:
    kind, items, cur = "changed", [], None
    for l in lines:
        if l.startswith("### "):
            kind = KINDS.get(l[4:].strip().lower(), "changed")
            continue
        if l.startswith("- "):
            if cur:
                items.append(cur)
            cur = [kind, l[2:].strip()]
        elif cur and l.startswith("  ") and l.strip():
            cur[1] += " " + l.strip()
        elif not l.strip() and cur:
            items.append(cur)
            cur = None
    if cur:
        items.append(cur)
    out = []
    for k, text in items:
        m = re.match(r"\*\*(.+?)\*\*", text)
        desc = m.group(1) if m else text
        desc = re.sub(r"[`*]", "", desc).strip().rstrip(".:")
        if len(desc) > 200:
            desc = desc[:197] + "..."
        out.append((k, desc))
    return out


def q(s: str) -> str:
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"') + '"'


def main() -> None:
    chart, changelog, version, image = sys.argv[1:5]
    text = open(chart).read()
    if re.search(r"^\s+artifacthub\.io/(images|changes):", text, re.M):
        sys.exit("Chart.yaml already has release annotations")
    block = ["  artifacthub.io/images: |",
             "    - name: keyfold-controller",
             f"      image: {image}:{version}",
             "      platforms:",
             "        - linux/amd64",
             "        - linux/arm64"]
    ch = entries(section(open(changelog).read(), version))
    if ch:
        block.append("  artifacthub.io/changes: |")
        for k, d in ch:
            block += [f"    - kind: {k}", f"      description: {q(d)}"]
    if not text.endswith("\n"):
        text += "\n"
    open(chart, "w").write(text + "\n".join(block) + "\n")


if __name__ == "__main__":
    main()
