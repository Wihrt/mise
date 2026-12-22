#!/usr/bin/env python3
"""Fake ACP agent for the acceptance tests of the `factory` workflow.

Started as `python3 agent.py <node id>`, it speaks JSON-RPC over stdin/stdout (`initialize`, `session/new`,
`session/prompt`). At each prompt it runs the script `fake/<node id>.sh` of the session's working directory, if there is
one, then answers with a `session/update` notification and `stopReason: end_turn`.
"""

import json
import subprocess
import sys
from pathlib import Path
from typing import Any

JSONRPC = "2.0"


def send(msg: dict[str, Any]) -> None:
    sys.stdout.write(json.dumps(msg) + "\n")
    sys.stdout.flush()


def run_script(role: str, cwd: str) -> str:
    script = Path(cwd) / "fake" / f"{role}.sh"
    if not script.is_file():
        return f"[{role}] no script"
    out = subprocess.run(["bash", str(script)], cwd=cwd, capture_output=True, text=True, check=False)
    return f"[{role}] rc={out.returncode} {out.stdout.strip()} {out.stderr.strip()}".strip()


def main() -> None:
    role = sys.argv[1]
    cwd = str(Path.cwd())
    for line in sys.stdin:
        if not line.strip():
            continue
        msg = json.loads(line)
        method, mid = msg.get("method"), msg.get("id")
        params = msg.get("params") or {}
        if method == "initialize":
            send(
                {
                    "jsonrpc": JSONRPC,
                    "id": mid,
                    "result": {
                        "protocolVersion": params.get("protocolVersion", 1),
                        "agentCapabilities": {"loadSession": False},
                        "authMethods": [],
                    },
                }
            )
        elif method == "session/new":
            cwd = params.get("cwd") or cwd
            send({"jsonrpc": JSONRPC, "id": mid, "result": {"sessionId": "fake-1"}})
        elif method == "session/prompt":
            text = run_script(role, cwd)
            send(
                {
                    "jsonrpc": JSONRPC,
                    "method": "session/update",
                    "params": {
                        "sessionId": params.get("sessionId"),
                        "update": {"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": text}},
                    },
                }
            )
            send({"jsonrpc": JSONRPC, "id": mid, "result": {"stopReason": "end_turn"}})
        elif mid is not None:
            send({"jsonrpc": JSONRPC, "id": mid, "error": {"code": -32601, "message": f"unknown {method}"}})


if __name__ == "__main__":
    main()
