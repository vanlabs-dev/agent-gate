#!/usr/bin/env bash
# Exports and verifies the audit log of the demo, then changes one approval in
# a copy and shows that the copy fails. Run it with `make demo-audit`.
set -euo pipefail

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
chmod 755 "$dir"

kubectl -n agent-gate-demo exec deployment/agent-gate -- /agent-gate-audit export \
  --dsn 'postgres://postgres@postgres:5432/agent_gate?sslmode=disable' >"$dir/audit.json"
verify() { docker run --rm --network none -v "$dir:/audit:ro" --entrypoint /agent-gate-audit agent-gate/gate:dev verify "/audit/$1"; }

python3 - "$dir" <<'PY'
import json, sys
d = sys.argv[1]
x = json.load(open(f"{d}/audit.json"))
last = None
for e in x["entries"]:
    key = (e["event"], e.get("approval_ref"))
    if key == last:
        continue  # the agent asks again every few seconds
    last = key
    detail = e.get("approver") or e.get("reason") or ""
    if e["event"] == "result":
        detail = "digest of the result: " + e["result_digest"][:19] + "..."
    print(f'{e["seq"]:>4}  {e["time"][11:19]}  {e["event"]:<18}{e.get("tool") or "":<22}{detail}')
PY
echo
echo "The export:"
verify audit.json
python3 - "$dir" <<'PY'
import json, sys
d = sys.argv[1]
x = json.load(open(f"{d}/audit.json"))
e = next((e for e in x["entries"] if e["event"] == "approved"), x["entries"][0])
e["approver"] = "someone-else"
json.dump(x, open(f"{d}/changed.json", "w"))
print(f'\nA copy with the approver of entry {e["seq"]} changed:')
PY
if verify changed.json; then
  echo "the changed copy passed, and it must not" >&2
  exit 1
fi
echo "The change is detected."
