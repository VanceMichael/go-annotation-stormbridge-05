#!/usr/bin/env bash
set -euo pipefail

database="${1:-./data/stormbridge-demo.json}"
binary="${STORMBRIDGE_BINARY:-./stormbridge}"

mkdir -p "$(dirname "$database")"
"$binary" seed --db "$database"
"$binary" report --db "$database"
"$binary" route rank --delay 20ms --timeout 1s
