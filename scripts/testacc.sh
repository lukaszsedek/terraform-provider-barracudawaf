#!/usr/bin/env bash
# Check / test against a lab WAF. Prompts for the password (never stored).
# Usage: scripts/testacc.sh <waf-host> [waf-own-ip-for-test-service] [port] [username]
#  1. logs in and lists services (read-only)
#  2. finds the WAF's own IP (or uses the one you pass) and asks before running the acceptance
#     tests, which create and destroy one test service + server on the device.
set -euo pipefail
host=${1:?usage: $0 <waf-host> [waf-interface-ip] [port] [username]}
ip=${2:-}
port=${3:-8443}
user=${4:-admin}
read -r -s -p "WAF password for $user@$host: " pw; echo
export WAF_BASE="https://$host:$port/restapi/v3.2" WAF_USER=$user WAF_PW=$pw WAF_IP=$ip

out=$(python3 -I - <<'PY'
import base64, json, os, re, ssl, urllib.request, urllib.error
ctx = ssl.create_default_context(); ctx.check_hostname = False; ctx.verify_mode = ssl.CERT_NONE
base = os.environ["WAF_BASE"]
def call(path, tok=None, body=None):
    req = urllib.request.Request(base + path, data=json.dumps(body).encode() if body else None,
        method="POST" if body else "GET", headers={"Content-Type": "application/json"})
    if tok: req.add_header("Authorization", "Basic " + base64.b64encode((tok.strip() + ":").encode()).decode())
    try:
        with urllib.request.urlopen(req, context=ctx, timeout=20) as r: return r.status, r.read().decode()
    except urllib.error.HTTPError as e: return e.code, e.read().decode()
    except Exception as e: return 0, str(e)
st, raw = call("/login", body={"username": os.environ["WAF_USER"], "password": os.environ["WAF_PW"]})
print(f"login: HTTP {st}")
if st != 200: print("  (401 = bad credentials, 0 = unreachable)", raw[:120] if st == 0 else ""); raise SystemExit(3)
tok = json.loads(raw)["token"]
st, body = call("/services?parameters=name", tok)
print(f"list services: HTTP {st}", body[:300])
def find(o, key, hits):
    if isinstance(o, dict):
        for k, v in o.items():
            if k == key and isinstance(v, str): hits.append(v)
            find(v, key, hits)
    elif isinstance(o, list):
        for v in o: find(v, key, hits)
hits = []
for p in ("/system/lan-configuration", "/system/wan-configuration"):
    st, b = call(p, tok)
    print(f"{p}: HTTP {st}", "" if st == 200 else b[:100])
    if st == 200:
        try: find(json.loads(b), "ip-address", hits)
        except ValueError: pass
ips = [h for h in dict.fromkeys(hits) if re.fullmatch(r"\d+\.\d+\.\d+\.\d+", h) and h != "0.0.0.0"]
print("WAF_CANDIDATE_IPS=" + ",".join(ips))
PY
) || { echo "$out"; exit 1; }
echo "$out" | grep -v '^WAF_CANDIDATE_IPS='
cands=$(echo "$out" | sed -n 's/^WAF_CANDIDATE_IPS=//p')
[ -n "$ip" ] || ip=${cands%%,*}
if [ -z "$ip" ]; then echo "Could not discover the WAF IP; re-run with it as 2nd argument."; exit 0; fi
echo; echo "Acceptance test would create service 'tfaccNNNN' on $ip:8099 plus one server, then destroy both."
read -r -p "Run it? [y/N] " yn
[[ "$yn" == [yY] ]] || { echo "skipped."; exit 0; }
export BARRACUDAWAF_HOST=$host BARRACUDAWAF_PORT=$port BARRACUDAWAF_USERNAME=$user \
       BARRACUDAWAF_PASSWORD=$pw BARRACUDAWAF_INSECURE=true BARRACUDAWAF_ACC_IP=$ip
TF_ACC=1 go test ./internal/provider -run TestAcc -v -count=1 -timeout 30m
