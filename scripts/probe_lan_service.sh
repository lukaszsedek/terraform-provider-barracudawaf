#!/usr/bin/env bash
# Lab probe: which vsite values does the WAF accept for a service on an IP of the second (LAN) NIC?
# Creates throwaway services named probe-<n> on the given IP, prints the WAF's answer, and deletes
# every one it manages to create. Password is typed here once and not stored.
# Usage: scripts/probe_lan_service.sh <waf-host> <lan-ip> [port] [username]
set -uo pipefail
host=${1:?usage: $0 <waf-host> <lan-ip> [port] [username]}
ip=${2:?usage: $0 <waf-host> <lan-ip> [port] [username]}
port=${3:-8443}; user=${4:-admin}
read -r -s -p "WAF password: " pw; echo
base="https://$host:$port/restapi/v3.2"
tok=$(curl -sk -m 15 -X POST "$base/login" -H 'Content-Type: application/json' \
  -d "$(printf '{"username":"%s","password":"%s"}' "$user" "$pw")" | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"].strip())')
unset pw
n=0
for vs in "<omitted>" default System Management; do
  n=$((n+1)); name="probe-$n"
  if [ "$vs" = "<omitted>" ]; then
    body=$(printf '{"name":"%s","ip-address":"%s","port":"8081","type":"HTTP","address-version":"IPv4"}' "$name" "$ip")
  else
    body=$(printf '{"name":"%s","ip-address":"%s","port":"8081","type":"HTTP","address-version":"IPv4","vsite":"%s"}' "$name" "$ip" "$vs")
  fi
  echo "=== vsite=$vs"
  out=$(curl -sk -m 90 -w '\nHTTP %{http_code}' -u "$tok:" -X POST "$base/services" -H 'Content-Type: application/json' -d "$body")
  echo "$out" | tail -3
  if echo "$out" | grep -q 'HTTP 201'; then
    echo "--- created; where does it live?"
    curl -sk -m 15 -u "$tok:" "$base/services/$name" | python3 -c 'import sys,json;d=json.load(sys.stdin)["data"];[print({k:v for k,v in s.items() if k in ("vsite","ip-address","type","name")}) for s in d.values()]'
    curl -sk -m 30 -o /dev/null -w "deleted: HTTP %{http_code}\n" -u "$tok:" -X DELETE "$base/services/$name"
  fi
done
echo "=== leftover probe services:"
curl -sk -m 15 -u "$tok:" "$base/services" | python3 -c 'import sys,json;print([k for k in json.load(sys.stdin).get("data",{}) if k.startswith("probe-")])'
