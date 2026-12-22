#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Regenerate types.yaml, config/crds, config/rbac and zz_generated.report.md
# from the pinned spec. RUNTIME is a krm-rest-runtime checkout (default: ../krm-rest-runtime).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd) root=$(cd "$here/../.." && pwd)
"$here/fetch-specs.sh"
runtime=${RUNTIME:-$root/../krm-rest-runtime}
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cp -R "$runtime/gen" "$scratch/gen"
for patch in "$here"/patches/*.patch; do
  git -C "$scratch" apply "$patch"
done
python3 "$scratch/gen/krmgen.py" "$here/vendor.yaml" "$root"
python3 "$runtime/gen/examples.py" "$root"
python3 "$here/rbac.py" "$root"
