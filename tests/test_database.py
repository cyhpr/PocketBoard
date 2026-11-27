"""Tests for PocketBoard's local SQLite storage."""

import tempfile
import unittest
from pathlib import Path

from pocketboard.database import NotesDatabase


class NotesDatabaseTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp_dir.cleanup)
        database_path = Path(self.temp_dir.name) / "notes.db"
        self.database = NotesDatabase(database_path)

    def test_create_update_search_and_delete_note(self) -> None:
        note_id = self.database.create_note()

        created = self.database.get_note(note_id)
        self.assertIsNotNone(created)
        self.assertEqual(created["title"], "")
        self.assertEqual(created["content"], "")

        self.database.update_note(note_id, "Project notes", "Remember the notebook test")
        updated = self.database.get_note(note_id)
        self.assertEqual(updated["title"], "Project notes")
        self.assertEqual(updated["content"], "Remember the notebook test")

        results = self.database.list_notes("notebook")
        self.assertEqual([item["id"] for item in results], [note_id])

        self.database.delete_note(note_id)
        self.assertIsNone(self.database.get_note(note_id))
        self.assertEqual(self.database.list_notes(), [])


if __name__ == "__main__":
    unittest.main()
