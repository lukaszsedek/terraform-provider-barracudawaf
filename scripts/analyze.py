#!/usr/bin/env python3
"""Summarize .runner/out.log from the acceptance run (read-only; no device access).

Usage: python3 -I scripts/analyze.py [log] [--arrays]
  default      : pass/fail/skip counts and one line per failure with the first error message
  --arrays     : print {resource: [api attrs that the device returns as JSON arrays]} as JSON
"""
import collections
import json
import re
import sys

args = [a for a in sys.argv[1:] if not a.startswith("--")]
log = open(args[0] if args else ".runner/out.log", errors="replace").read()

if "--arrays" in sys.argv:
    out = collections.defaultdict(set)
    cur = None
    for line in log.splitlines():
        m = re.match(r"=== RUN\s+TestAccAllResources/(\S+)", line)
        if m:
            cur = m.group(1)
        m = re.search(r"RAW GET .*?\): (\{.*)", line)
        if m and cur:
            try:
                data = json.loads(m.group(1))
            except ValueError:
                continue  # truncated line
            def walk(o):
                if isinstance(o, dict):
                    for k, v in o.items():
                        if isinstance(v, list):
                            out[cur].add(k)
                        walk(v)
            walk(data)
    print(json.dumps({k: sorted(v) for k, v in sorted(out.items())}, indent=1))
    sys.exit(0)

res = {}
for m in re.finditer(r"^\s+--- (PASS|FAIL|SKIP): TestAccAllResources/(\S+)", log, re.M):
    res[m.group(2)] = m.group(1)

# Split into per-test blocks to find the first error text of each failure.
blocks = re.split(r"^=== RUN\s+TestAccAllResources/", log, flags=re.M)[1:]
errs = {}
for b in blocks:
    name = b.split("\n", 1)[0].strip()
    if res.get(name) != "FAIL":
        continue
    msg = ""
    m = re.search(r"(barracuda waf: [^\n]*(?:\n\s+[^\n]*)?)", b)
    if m:
        msg = " ".join(m.group(1).split())
    else:
        m = re.search(r"(fixture setup failed:[^\n]*|Error: [^\n]*|ImportStateVerify[^\n]*\n[^\n]*\n[^\n]*\n[^\n]*|After applying[^\n]*|Provider produced[^\n]*)", b)
        msg = " ".join(m.group(1).split()) if m else "(see log)"
    errs[name] = msg[:300]

c = collections.Counter(res.values())
print(f"PASS={c['PASS']} FAIL={c['FAIL']} SKIP={c['SKIP']} total={len(res)}")
for n in sorted(errs):
    print(f"FAIL {n}: {errs[n]}")
for n, r in sorted(res.items()):
    if r == "SKIP":
        print(f"SKIP {n}")
