#!/usr/bin/env bash
# Run the acceptance tests against a lab WAF. Prompts for the password (never stored).
# Usage: scripts/testacc.sh <waf-host> <waf-own-ip-for-test-service> [port] [username]
set -euo pipefail
host=${1:?usage: $0 <waf-host> <waf-interface-ip> [port] [username]}
ip=${2:?usage: $0 <waf-host> <waf-interface-ip> [port] [username]}
port=${3:-8443}
user=${4:-admin}
read -r -s -p "WAF password for $user@$host: " pw; echo
export BARRACUDAWAF_HOST=$host BARRACUDAWAF_PORT=$port BARRACUDAWAF_USERNAME=$user \
       BARRACUDAWAF_PASSWORD=$pw BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=$ip

code=$(curl -sk -m 10 -o /dev/null -w '%{http_code}' -X POST "https://$host:$port/restapi/v3.2/login" \
  -H 'Content-Type: application/json' -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" || true)
echo "login check: HTTP $code (200 = ok, 401 = bad credentials, 000 = unreachable)"
[ "$code" = 200 ] || exit 1
TF_ACC=1 go test ./internal/provider -run TestAcc -v -count=1 -timeout 30m
