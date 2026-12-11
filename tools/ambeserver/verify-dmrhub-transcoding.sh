#!/bin/sh
# Verify the effective dmr.transcoding configuration of DMRHub.
# The API token is read from stdin so that it never appears in a command line.
set -e
read -r TOKEN
code=$(curl -sS --max-time 10 -o /tmp/dmrhub-cfg.json -w '%{http_code}' \
	-H "Authorization: Bearer $TOKEN" http://127.0.0.1:3005/api/v1/config)
echo "http=$code"
test "$code" = "200"
python3 - <<'PY'
import json

data = json.load(open("/tmp/dmrhub-cfg.json"))


def walk(node, path=""):
    if isinstance(node, dict):
        for key, value in node.items():
            walk(value, f"{path}.{key}")
    elif isinstance(node, list):
        print(f"{path} = {json.dumps(node)[:200]}")
    elif isinstance(node, str) and any(
            s in path.lower() for s in ("transcod", "ambe", "visib", "webtransport")):
        print(f"{path} = {node}")


walk(data)
PY
