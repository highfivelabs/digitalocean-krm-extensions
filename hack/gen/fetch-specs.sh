#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Download the vendor's OpenAPI spec at the commit vendor.yaml pins, and
# bundle its files into one (bundle_digitalocean.py).
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p specs
if [ ! -s specs/digitalocean.json ]; then
  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  git -C "$tmp" init -q && git -C "$tmp" fetch -q --depth 1 https://github.com/digitalocean/openapi be594014a40a814cae77ebd884eb9f9fa4a9c03c && git -C "$tmp" checkout -q FETCH_HEAD -- specification
  python3 bundle_digitalocean.py "$tmp/specification" specs/digitalocean.json
fi
