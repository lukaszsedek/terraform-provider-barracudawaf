#!/usr/bin/env bash
# Read-only: prints GET responses for the given API paths (pretty JSON, first 80 lines each).
# Password is typed here once and not stored.
# Usage: scripts/get.sh <waf-host> <path> [<path> ...]      e.g. scripts/get.sh 1.2.3.4 vsites vsites/default
set -euo pipefail
host=${1:?usage: $0 <waf-host> <path> [<path> ...]}; shift
port=${WAF_PORT:-8443}; user=${WAF_USER:-admin}
read -r -s -p "WAF password: " pw; echo
tok=$(curl -sk -m 15 -X POST "https://$host:$port/restapi/v3.2/login" -H 'Content-Type: application/json' \
  -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"].strip())')
unset pw
for p in "$@"; do
  echo "=== GET /$p"
  curl -sk -m 15 -u "$tok:" "https://$host:$port/restapi/v3.2/$p" | python3 -m json.tool | grep -v -iE 'password|secret|key"' | head -80
done
