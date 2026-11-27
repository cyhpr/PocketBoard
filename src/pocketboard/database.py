"""Small SQLite storage layer for notes."""

from __future__ import annotations

import sqlite3
from datetime import datetime, timezone
from pathlib import Path
from typing import Any


def _now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


class NotesDatabase:
    """Owns the local notes database and its schema."""

    def __init__(self, path: Path | None = None) -> None:
        data_dir = Path.home() / ".local" / "share" / "pocketboard"
        data_dir.mkdir(parents=True, exist_ok=True)
        self.path = path or data_dir / "notes.db"
        self._initialize()

    def _connect(self) -> sqlite3.Connection:
        connection = sqlite3.connect(self.path)
        connection.row_factory = sqlite3.Row
        return connection

    def _initialize(self) -> None:
        with self._connect() as connection:
            connection.execute(
                """
                CREATE TABLE IF NOT EXISTS notes (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    title TEXT NOT NULL DEFAULT '',
                    content TEXT NOT NULL DEFAULT '',
                    created_at TEXT NOT NULL,
                    updated_at TEXT NOT NULL
                )
                """
            )
            connection.execute(
                "CREATE INDEX IF NOT EXISTS notes_updated_at_idx "
                "ON notes(updated_at DESC)"
            )

    def create_note(self) -> int:
        timestamp = _now()
        with self._connect() as connection:
            cursor = connection.execute(
                "INSERT INTO notes(title, content, created_at, updated_at) "
                "VALUES('', '', ?, ?)",
                (timestamp, timestamp),
            )
            return int(cursor.lastrowid)

    def get_note(self, note_id: int) -> dict[str, Any] | None:
        with self._connect() as connection:
            row = connection.execute(
                "SELECT id, title, content, created_at, updated_at "
                "FROM notes WHERE id = ?",
                (note_id,),
            ).fetchone()
            return dict(row) if row is not None else None

    def list_notes(self, query: str = "") -> list[dict[str, Any]]:
        search = f"%{query.strip()}%"
        with self._connect() as connection:
            rows = connection.execute(
                """
                SELECT id, title, content, created_at, updated_at
                FROM notes
                WHERE (? = '' OR title LIKE ? OR content LIKE ?)
                ORDER BY updated_at DESC, id DESC
                """,
                (query.strip(), search, search),
            ).fetchall()
            return [dict(row) for row in rows]

    def update_note(self, note_id: int, title: str, content: str) -> None:
        with self._connect() as connection:
            connection.execute(
                "UPDATE notes SET title = ?, content = ?, updated_at = ? "
                "WHERE id = ?",
                (title.strip(), content, _now(), note_id),
            )

    def delete_note(self, note_id: int) -> None:
        with self._connect() as connection:
            connection.execute("DELETE FROM notes WHERE id = ?", (note_id,))
