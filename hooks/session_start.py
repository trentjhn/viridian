#!/usr/bin/env python3
"""
Viridian — SessionStart hook
Reads recent session memories from SQLite and injects them as
additionalContext so Claude Code starts with cross-session context.

CRITICAL: This hook must NEVER fail or raise exceptions.
A crash here could block Claude Code session startup.
"""

import sys
import json
import os
import sqlite3
from datetime import datetime, timezone

DB_PATH = os.path.expanduser("~/.local/share/viridian/session.db")

MAX_SESSIONS = 5
MAX_FILES_SHOWN = 7


def format_duration(secs):
    """Format seconds as human-readable duration."""
    if secs is None or secs <= 0:
        return "unknown"
    if secs < 60:
        return f"{secs}s"
    if secs < 3600:
        return f"{secs // 60}min"
    hours = secs // 3600
    mins = (secs % 3600) // 60
    return f"{hours}h{mins:02d}m"


def format_time_ago(iso_str):
    """Format ISO timestamp as relative time."""
    if not iso_str:
        return "unknown"
    try:
        then = datetime.fromisoformat(iso_str)
        if then.tzinfo is None:
            then = then.replace(tzinfo=timezone.utc)
        now = datetime.now(timezone.utc)
        delta = now - then
        secs = int(delta.total_seconds())
        if secs < 60:
            return "just now"
        if secs < 3600:
            return f"{secs // 60}m ago"
        if secs < 86400:
            return f"{secs // 3600}h ago"
        days = secs // 86400
        if days == 1:
            return "yesterday"
        return f"{days} days ago"
    except (ValueError, TypeError):
        return "unknown"


def format_files(files_json):
    """Format file list with overflow."""
    try:
        files = json.loads(files_json) if files_json else []
    except (json.JSONDecodeError, TypeError):
        return ""
    if not files:
        return ""
    # Use basenames for readability
    basenames = [os.path.basename(f) for f in files]
    if len(basenames) <= MAX_FILES_SHOWN:
        return "Files: " + ", ".join(basenames)
    shown = ", ".join(basenames[:MAX_FILES_SHOWN])
    return f"Files: {shown}, +{len(basenames) - MAX_FILES_SHOWN} more"


def build_context(project):
    """Build injection context from recent session memories."""
    if not os.path.isfile(DB_PATH):
        return ""

    try:
        conn = sqlite3.connect(DB_PATH)
        conn.row_factory = sqlite3.Row
        rows = conn.execute(
            """SELECT * FROM session_memory
               WHERE project = ?
               ORDER BY created_at DESC
               LIMIT ?""",
            (project, MAX_SESSIONS),
        ).fetchall()
        conn.close()
    except (sqlite3.Error, sqlite3.OperationalError):
        return ""

    if not rows:
        return ""

    sections = []
    for i, row in enumerate(rows):
        time_ago = format_time_ago(row["ended_at"])
        duration = format_duration(row["duration_secs"])
        model = row["model"] or "unknown"
        turns = row["turns"] or 0

        header = f"## {'Recent Session' if i == 0 else 'Previous Session' if i == 1 else time_ago}: {time_ago} ({duration}, {model}, {turns} turns)"

        parts = [header]

        files_line = format_files(row["files_touched"])
        if files_line:
            parts.append(files_line)

        summary = row["final_summary"] or ""
        if summary:
            # Take first 2 sentences or 200 chars for older sessions
            if i == 0:
                # Most recent: more detail
                lines = summary.split("\n")
                preview = "\n".join(lines[:5])
                if len(preview) > 500:
                    preview = preview[:500] + "..."
                parts.append(f"Summary: {preview}")
            else:
                # Older: brief
                if len(summary) > 200:
                    summary = summary[:200] + "..."
                parts.append(f"Summary: {summary}")

        # User messages only for most recent session
        if i == 0:
            try:
                messages = json.loads(row["user_messages"]) if row["user_messages"] else []
            except (json.JSONDecodeError, TypeError):
                messages = []
            if messages:
                parts.append("")
                parts.append("Key messages:")
                for msg in messages[-5:]:  # Last 5 most recent
                    # Truncate for injection
                    display = msg[:150] + "..." if len(msg) > 150 else msg
                    parts.append(f'- "{display}"')

        sections.append("\n".join(parts))

    return f'<viridian-memory project="{project}">\n' + "\n\n".join(sections) + "\n</viridian-memory>"


def main():
    try:
        raw = sys.stdin.read()
        payload = json.loads(raw) if raw.strip() else {}

        cwd = payload.get("cwd", os.getcwd())
        project = os.path.basename(cwd)

        context = build_context(project)

        if context:
            result = {"additionalContext": context}
            print(json.dumps(result))

    except Exception as e:
        print(f"[viridian session_start hook error] {e}", file=sys.stderr)

    sys.exit(0)


if __name__ == "__main__":
    main()
