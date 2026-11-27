#!/usr/bin/env bash
# Check / test against a lab WAF. Prompts for the password (never stored).
# Usage: scripts/testacc.sh <waf-host> [waf-own-ip-for-test-service] [port] [username]
#  - without the IP: read-only check (login + list services), changes nothing
#  - with the IP: also runs the acceptance tests (creates and destroys a test service + server)
set -euo pipefail
host=${1:?usage: $0 <waf-host> [waf-interface-ip] [port] [username]}
ip=${2:-}
port=${3:-8443}
user=${4:-admin}
read -r -s -p "WAF password for $user@$host: " pw; echo
base="https://$host:$port/restapi/v3.2"
resp=$(curl -sk -m 15 -w '\n%{http_code}' -X POST "$base/login" -H 'Content-Type: application/json' \
  -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" || true)
code=${resp##*$'\n'}; body=${resp%$'\n'*}
echo "login: HTTP $code (200 = ok, 401 = bad credentials, 000 = unreachable)"
[ "$code" = 200 ] || { echo "stopping."; exit 1; }
token=$(printf '%s' "$body" | sed -n 's/.*"token" *: *"\([^"\\]*\).*/\1/p')
echo "--- GET /services (read-only), first 600 chars:"
curl -sk -m 15 -u "$token:" "$base/services?parameters=name,ip-address,port" | cut -c1-600; echo
if [ -z "$ip" ]; then echo "No IP given: skipping acceptance tests."; exit 0; fi
export BARRACUDAWAF_HOST=$host BARRACUDAWAF_PORT=$port BARRACUDAWAF_USERNAME=$user \
       BARRACUDAWAF_PASSWORD=$pw BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=$ip
TF_ACC=1 go test ./internal/provider -run TestAcc -v -count=1 -timeout 30m
