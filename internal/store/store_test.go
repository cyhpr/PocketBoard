package store

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestNotesCreateSaveSearchAndReopen(t *testing.T) {
	dir := t.TempDir()

	db, err := OpenAt(dir)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}

	id, err := db.CreateNote()
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if err := db.UpdateNote(id, "My project", "A note about PocketBoard"); err != nil {
		t.Fatalf("UpdateNote: %v", err)
	}

	note, err := db.GetNote(id)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if note.Title != "My project" || note.Content != "A note about PocketBoard" {
		t.Fatalf("unexpected note: %#v", note)
	}

	results, err := db.ListNotes("PocketBoard")
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(results) != 1 || results[0].ID != id {
		t.Fatalf("unexpected search results: %#v", results)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := OpenAt(dir)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer reopened.Close()

	persisted, err := reopened.GetNote(id)
	if err != nil {
		t.Fatalf("GetNote after reopen: %v", err)
	}
	if persisted.Title != "My project" {
		t.Fatalf("note did not persist: %#v", persisted)
	}
}

func TestPhotoIsCopiedAndCanBeRemoved(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenAt(dir)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	defer db.Close()

	noteID, err := db.CreateNote()
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	source := filepath.Join(t.TempDir(), "sample.png")
	imageFile, err := os.Create(source)
	if err != nil {
		t.Fatalf("create fixture: %v", err)
	}
	fixture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	fixture.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(imageFile, fixture); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	if err := imageFile.Close(); err != nil {
		t.Fatalf("close fixture: %v", err)
	}

	photo, err := db.AddPhoto(noteID, source)
	if err != nil {
		t.Fatalf("AddPhoto: %v", err)
	}
	copiedPath := db.PhotoPath(photo)
	if _, err := os.Stat(copiedPath); err != nil {
		t.Fatalf("copied photo does not exist: %v", err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("original photo should remain untouched: %v", err)
	}

	photos, err := db.ListPhotos(noteID)
	if err != nil {
		t.Fatalf("ListPhotos: %v", err)
	}
	if len(photos) != 1 || photos[0].ID != photo.ID {
		t.Fatalf("unexpected photos: %#v", photos)
	}

	if err := db.RemovePhoto(photo.ID); err != nil {
		t.Fatalf("RemovePhoto: %v", err)
	}
	if _, err := os.Stat(copiedPath); !os.IsNotExist(err) {
		t.Fatalf("copied photo should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("original photo must remain untouched after removal: %v", err)
	}
}

func TestRejectsNonImageFiles(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenAt(dir)
	if err != nil {
		t.Fatalf("OpenAt: %v", err)
	}
	defer db.Close()

	noteID, err := db.CreateNote()
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	source := filepath.Join(t.TempDir(), "not-an-image.txt")
	if err := os.WriteFile(source, []byte("plain text"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := db.AddPhoto(noteID, source); err == nil {
		t.Fatal("AddPhoto accepted a non-image file")
	}
}
