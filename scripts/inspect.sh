#!/usr/bin/env bash
# Read-only: prints what the WAF returns for GET <path> (default: a service and its ssl-security group).
# Password is typed here once and not stored.
# Usage: scripts/inspect.sh <waf-host> <service-name> [port] [username]
set -euo pipefail
host=${1:?usage: $0 <waf-host> <service-name> [port] [username]}
svc=${2:?usage: $0 <waf-host> <service-name> [port] [username]}
port=${3:-8443}; user=${4:-admin}
read -r -s -p "WAF password: " pw; echo
tok=$(curl -sk -m 15 -X POST "https://$host:$port/restapi/v3.2/login" -H 'Content-Type: application/json' \
  -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"].strip())')
unset pw
for p in "services/$svc" "services/$svc/ssl-security" "certificates"; do
  echo "=== GET /$p"
  out=$(curl -sk -m 15 -u "$tok:" "https://$host:$port/restapi/v3.2/$p" | python3 -m json.tool)
  case "$p" in */ssl-security) echo "$out" | grep -v -iE 'cipher|password|key' | head -60 ;; *) echo "$out" | grep -iE '"(name|certificate|ecdsa-certificate|status|type|data|id)"|certificate' | head -40 ;; esac
done
