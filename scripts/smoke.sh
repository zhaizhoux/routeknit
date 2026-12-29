#!/usr/bin/env bash
set -euo pipefail

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

go build -o "$TMP_DIR/routeknit" ./cmd/routeknit

"$TMP_DIR/routeknit" version | grep -q "routeknit v"

"$TMP_DIR/routeknit" demo --html "$TMP_DIR/sim.html" > "$TMP_DIR/demo.txt"
grep -q "always-frontier" "$TMP_DIR/demo.txt"
grep -q "smart-tiered-v1" "$TMP_DIR/demo.txt"
grep -q "<svg" "$TMP_DIR/sim.html"

echo "smoke test passed"
