#!/usr/bin/env python3
"""
Viridian — Stop hook
Parses the session transcript at session end and writes a structured
memory record to SQLite for cross-session context injection.

CRITICAL: This hook must NEVER fail or raise exceptions.
A crash here could disrupt Claude Code session teardown.
All errors are swallowed and logged to stderr only.
"""

import sys
import json
import os
import sqlite3
from datetime import datetime, timezone

DB_PATH = os.path.expanduser("~/.local/share/viridian/session.db")

SCHEMA = """
CREATE TABLE IF NOT EXISTS session_memory (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id      TEXT NOT NULL UNIQUE,
    project         TEXT NOT NULL,
    started_at      TEXT,
    ended_at        TEXT,
    duration_secs   INTEGER,
    model           TEXT,
    total_tokens    INTEGER,
    turns           INTEGER,
    files_touched   TEXT,
    user_messages   TEXT,
    final_summary   TEXT,
    tools_used      TEXT,
    created_at      TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_memory_project ON session_memory(project);
CREATE INDEX IF NOT EXISTS idx_memory_created ON session_memory(created_at DESC);
"""

MIN_MSG_LEN = 30
MAX_MESSAGES = 15
MAX_MSG_CHARS = 500
MIN_SUMMARY_LEN = 100
MAX_SUMMARY_CHARS = 2000
MIN_TURNS = 2


def parse_transcript(path):
    """Parse JSONL transcript and extract memory-worthy data."""
    user_messages = []
    files = set()
    tools = {}
    model = ""
    total_input = 0
    total_output = 0
    assistant_turns = 0
    last_text = ""

    with open(path, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            try:
                record = json.loads(line)
            except (json.JSONDecodeError, ValueError):
                continue

            rec_type = record.get("type", "")
            message = record.get("message", {})
            content = message.get("content", [])

            if rec_type == "user":
                for block in content:
                    if block.get("type") == "text":
                        text = block.get("text", "").strip()
                        if len(text) >= MIN_MSG_LEN:
                            user_messages.append(text[:MAX_MSG_CHARS])

            elif rec_type == "assistant":
                assistant_turns += 1
                model = message.get("model", "") or model
                usage = message.get("usage", {})
                total_input += usage.get("input_tokens", 0)
                total_output += usage.get("output_tokens", 0)

                texts = []
                for block in content:
                    btype = block.get("type", "")
                    if btype == "text":
                        texts.append(block.get("text", ""))
                    elif btype == "tool_use":
                        tool_name = block.get("name", "")
                        if tool_name:
                            tools[tool_name] = tools.get(tool_name, 0) + 1
                        tool_input = block.get("input", {})
                        if isinstance(tool_input, dict):
                            for key in ("file_path", "path"):
                                fp = tool_input.get(key, "")
                                if fp and isinstance(fp, str):
                                    files.add(fp)

                combined = "\n\n".join(texts).strip()
                if len(combined) >= MIN_SUMMARY_LEN:
                    last_text = combined

    # Cap user messages to most recent
    if len(user_messages) > MAX_MESSAGES:
        user_messages = user_messages[-MAX_MESSAGES:]

    return {
        "user_messages": user_messages,
        "files_touched": sorted(files),
        "tools_used": tools,
        "model": model,
        "total_tokens": total_input + total_output,
        "turns": assistant_turns,
        "final_summary": last_text[:MAX_SUMMARY_CHARS] if last_text else "",
    }


def write_record(session_id, project, data, transcript_path):
    """Write session memory record to SQLite."""
    os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)

    ended_at = datetime.now(timezone.utc).isoformat()
    started_at = ended_at
    duration_secs = 0

    try:
        stat = os.stat(transcript_path)
        birth = getattr(stat, "st_birthtime", stat.st_ctime)
        started_at = datetime.fromtimestamp(birth, tz=timezone.utc).isoformat()
        duration_secs = max(0, int(stat.st_mtime - birth))
    except OSError:
        pass

    with sqlite3.connect(DB_PATH) as conn:
        for stmt in SCHEMA.split(";"):
            stmt = stmt.strip()
            if stmt:
                conn.execute(stmt)
        conn.commit()

        conn.execute(
            """INSERT OR REPLACE INTO session_memory
               (session_id, project, started_at, ended_at, duration_secs,
                model, total_tokens, turns, files_touched, user_messages,
                final_summary, tools_used)
               VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)""",
            (
                session_id,
                project,
                started_at,
                ended_at,
                duration_secs,
                data["model"],
                data["total_tokens"],
                data["turns"],
                json.dumps(data["files_touched"]),
                json.dumps(data["user_messages"]),
                data["final_summary"],
                json.dumps(data["tools_used"]),
            ),
        )
        conn.commit()


def main():
    try:
        raw = sys.stdin.read()
        payload = json.loads(raw) if raw.strip() else {}

        session_id = payload.get("session_id", "")
        transcript_path = payload.get("transcript_path", "")

        if not session_id or not transcript_path:
            sys.exit(0)

        if not os.path.isfile(transcript_path):
            sys.exit(0)

        data = parse_transcript(transcript_path)

        # Skip very short sessions
        if data["turns"] < MIN_TURNS:
            sys.exit(0)

        # Derive project name from CWD (fallback to transcript path)
        cwd = os.getcwd()
        project = os.path.basename(cwd)

        write_record(session_id, project, data, transcript_path)

    except Exception as e:
        print(f"[viridian stop hook error] {e}", file=sys.stderr)

    sys.exit(0)


if __name__ == "__main__":
    main()
