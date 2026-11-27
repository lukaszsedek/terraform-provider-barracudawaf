#!/usr/bin/env bash
# Read-only: logs in, then tries token spellings against GET /services and prints HTTP codes only.
set -euo pipefail
host=${1:?usage: $0 <waf-host> [port] [username]}; port=${2:-8443}; user=${3:-admin}
read -r -s -p "WAF password for $user@$host: " pw; echo
base="https://$host:$port/restapi/v3.2"
export WAF_PW=$pw WAF_USER=$user WAF_BASE=$base
python3 -I - <<'PY'
import base64, json, os, ssl, urllib.request, urllib.error
ctx = ssl.create_default_context(); ctx.check_hostname = False; ctx.verify_mode = ssl.CERT_NONE
base = os.environ["WAF_BASE"]
def call(path, auth=None, body=None):
    req = urllib.request.Request(base + path, data=json.dumps(body).encode() if body else None,
                                 method="POST" if body else "GET", headers={"Content-Type": "application/json"})
    if auth is not None:
        req.add_header("Authorization", "Basic " + base64.b64encode(auth.encode()).decode())
    try:
        with urllib.request.urlopen(req, context=ctx, timeout=15) as r: return r.status, r.read().decode()
    except urllib.error.HTTPError as e: return e.code, e.read().decode()
st, raw = call("/login", body={"username": os.environ["WAF_USER"], "password": os.environ["WAF_PW"]})
print("login:", st, "| raw response length:", len(raw), "| raw tail:", repr(raw[-20:]) if len(raw) < 400 else "(long)")
tok = json.loads(raw)["token"]
print("token length:", len(tok), "| ends with:", repr(tok[-4:]), "| prefix:", repr(tok[:6]))
variants = {
 "token + ':'            (docs, newline trimmed)": tok.strip() + ":",
 "token + '\\n' + ':'     (as returned, no trim)  ": tok + ":",
 "token only, no colon    (python script style)   ": tok,
 "token trimmed, no colon                          ": tok.strip(),
}
for name, a in variants.items():
    code, body = call("/services?parameters=name", auth=a)
    print(f"{code}  {name}", "" if code == 200 else "| " + body[:90].replace("\n"," "))
PY
