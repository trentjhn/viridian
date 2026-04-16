#!/usr/bin/env python3
"""
Viridian — PreToolUse hook
Intercepts every Claude Code tool call and writes metadata to SQLite.

CRITICAL: This hook must NEVER fail or raise exceptions.
A crash here blocks Claude Code tool execution entirely.
All errors are swallowed and logged to stderr only.
"""

import sys
import json
import os
import sqlite3
from datetime import datetime, timezone

DB_PATH = os.path.expanduser("~/.local/share/viridian/session.db")


def ensure_db(conn: sqlite3.Connection) -> None:
    conn.execute("""
        CREATE TABLE IF NOT EXISTS tool_events (
            id          INTEGER PRIMARY KEY AUTOINCREMENT,
            ts          TEXT NOT NULL,
            session_id  TEXT,
            tool_name   TEXT NOT NULL,
            input_json  TEXT,
            phase       TEXT DEFAULT 'pre'
        )
    """)
    conn.commit()


def _enrich_line_numbers(tool_name: str, inp: dict) -> None:
    """Add _viridian_line to Edit/Write/MultiEdit inputs for the file viewer."""
    try:
        file_path = inp.get("file_path", "")
        if not file_path or not os.path.isfile(file_path):
            return

        if tool_name == "Write":
            inp["_viridian_line"] = 1
            return

        if tool_name == "Edit":
            old_str = inp.get("old_string", "")
            if not old_str:
                return
            with open(file_path) as f:
                content = f.read()
            pos = content.find(old_str)
            if pos >= 0:
                inp["_viridian_line"] = content[:pos].count("\n") + 1
            return

        if tool_name == "MultiEdit":
            edits = inp.get("edits", [])
            if not edits:
                return
            with open(file_path) as f:
                content = f.read()
            lines = []
            for edit in edits:
                old_str = edit.get("old_string", "")
                if old_str:
                    pos = content.find(old_str)
                    if pos >= 0:
                        lines.append(content[:pos].count("\n") + 1)
                    else:
                        lines.append(-1)
                else:
                    lines.append(-1)
            inp["_viridian_lines"] = lines
    except Exception:
        pass


def main() -> None:
    try:
        # Claude Code passes hook payload via stdin as JSON
        raw = sys.stdin.read()
        payload = json.loads(raw) if raw.strip() else {}

        tool_name = payload.get("tool_name", "unknown")
        session_id = payload.get("session_id", "")
        inp = payload.get("tool_input", {})
        _enrich_line_numbers(tool_name, inp)
        tool_input = json.dumps(inp)
        ts = datetime.now(timezone.utc).isoformat()

        # Ensure data directory exists
        os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)

        with sqlite3.connect(DB_PATH) as conn:
            ensure_db(conn)
            conn.execute(
                "INSERT INTO tool_events (ts, session_id, tool_name, input_json, phase) VALUES (?, ?, ?, ?, ?)",
                (ts, session_id, tool_name, tool_input, "pre"),
            )
            conn.commit()

    except Exception as e:
        # NEVER propagate — a crash here blocks Claude Code
        print(f"[viridian hook error] {e}", file=sys.stderr)

    # Exit 0 = allow tool execution to proceed
    # Exit 2 = block tool + show message (never do this accidentally)
    sys.exit(0)


if __name__ == "__main__":
    main()
