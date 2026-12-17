#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Merge gate for CI. Usage: ci-gate.sh <test> <chart> <e2e> <changes>
# Allow-list: only "success" and "skipped" (docs-only change) pass. A job
# GitHub found no runner for reports "abandoned", which a deny-list of
# failure/cancelled let through untested.
set -eu
echo "test: $1  chart: $2  e2e: $3  changes: $4"
for r in "$1" "$2" "$3"; do
  case "$r" in
    success|skipped) ;;
    *) echo "a required job did not succeed: '$r'"; exit 1 ;;
  esac
done
[ "$4" = success ] || { echo "change detection did not succeed: '$4'"; exit 1; }
echo ok
