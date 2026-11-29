#!/usr/bin/env bash
# Long-lived acceptance runner. Type the WAF password ONCE; it stays in this process only.
# It then waits for requests in .runner/request and only ever runs:
#   acc <regex>   -> go test ./internal/provider -run 'TestAccAllResources/(<regex>)'   (regex charset-checked)
#   sweep         -> removes leftover "tfacc*" top-level objects
#   quit          -> exits (the password disappears with the process)
# Anything else is rejected. Output: .runner/out.log, state: .runner/status.
# Usage: scripts/runner.sh <waf-host> <waf-own-ip> [port] [username] [lan-ip]
set -uo pipefail
host=${1:?usage: $0 <waf-host> <waf-ip> [port] [username]}
ip=${2:?usage: $0 <waf-host> <waf-ip> [port] [username]}
port=${3:-8443}
user=${4:-admin}
lan=${5:-}
dir="$(cd "$(dirname "$0")/.." && pwd)/.runner"
mkdir -p "$dir"; rm -f "$dir/request"
read -r -s -p "WAF password for $user@$host (asked once): " pw; echo
code=$(curl -sk -m 15 -o /dev/null -w '%{http_code}' -X POST "https://$host:$port/restapi/v3.2/login" \
  -H 'Content-Type: application/json' -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" || true)
[ "$code" = 200 ] || { echo "login failed (HTTP $code)"; echo "login-failed $code" > "$dir/status"; exit 1; }
export BARRACUDAWAF_HOST=$host BARRACUDAWAF_PORT=$port BARRACUDAWAF_USERNAME=$user \
       BARRACUDAWAF_PASSWORD=$pw BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=$ip BARRACUDAWAF_ACC_LAN_IP=$lan TF_ACC=1
unset pw
echo "ready" > "$dir/status"; echo "Runner ready. Leave this tab open; quit with Ctrl-C."
while true; do
  if [ -f "$dir/request" ]; then
    req=$(cat "$dir/request"); rm -f "$dir/request"
    case "$req" in
      quit) echo quit > "$dir/status"; break ;;
      sweep)
        echo running-sweep > "$dir/status"
        go test ./internal/provider -run '^TestAccSweep$' -v -count=1 > "$dir/out.log" 2>&1
        echo "done $?" > "$dir/status" ;;
      test\ *)
        re=${req#test }
        if [[ ! "$re" =~ ^[A-Za-z0-9_|^\$()]*$ ]] || [[ "$re" != *TestAcc* && "$re" != "^"* ]]; then echo "rejected-regex" > "$dir/status"; continue; fi
        echo "running test $re" > "$dir/status"
        go test ./internal/provider -run "$re" -v -count=1 -timeout 2h > "$dir/out.log" 2>&1
        echo "done $?" > "$dir/status" ;;
      acc\ *)
        re=${req#acc }
        if [[ ! "$re" =~ ^[A-Za-z0-9_|.^\$*()+-]*$ ]]; then echo "rejected-regex" > "$dir/status"; continue; fi
        echo "running $re" > "$dir/status"
        go test ./internal/provider -run "TestAccAllResources/($re)" -v -count=1 -timeout 5h > "$dir/out.log" 2>&1
        echo "done $?" > "$dir/status" ;;
      *) echo "rejected: unknown request" > "$dir/status" ;;
    esac
  fi
  sleep 2
done
