package store

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const maxPhotoBytes = 20 << 20

type Note struct {
	ID        int64
	Title     string
	Content   string
	CreatedAt string
	UpdatedAt string
}

type Attachment struct {
	ID           int64
	NoteID       int64
	RelativePath string
	OriginalName string
	CreatedAt    string
}

type Store struct {
	db  *sql.DB
	dir string
}

func Open() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find home directory: %w", err)
	}
	return OpenAt(filepath.Join(home, ".local", "share", "pocketboard"))
}

// OpenAt opens or creates a PocketBoard database in dir. The notes table is
// intentionally compatible with the first Python version of PocketBoard.
func OpenAt(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	dbPath := filepath.Join(dir, "notes.db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_foreign_keys=on&_busy_timeout=5000"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to SQLite database: %w", err)
	}

	schema := []string{
		`CREATE TABLE IF NOT EXISTS notes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS notes_updated_at_idx
			ON notes(updated_at DESC)`,
		`CREATE TABLE IF NOT EXISTS attachments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
			relative_path TEXT NOT NULL,
			original_name TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS attachments_note_id_idx
			ON attachments(note_id)`,
	}
	for _, statement := range schema {
		if _, err := db.Exec(statement); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("initialize database: %w", err)
		}
	}

	return &Store{db: db, dir: dir}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DataDir() string {
	return s.dir
}

func (s *Store) CreateNote() (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(
		"INSERT INTO notes(title, content, created_at, updated_at) VALUES('', '', ?, ?)",
		now, now,
	)
	if err != nil {
		return 0, fmt.Errorf("create note: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read new note id: %w", err)
	}
	return id, nil
}

func (s *Store) GetNote(id int64) (Note, error) {
	var note Note
	err := s.db.QueryRow(
		"SELECT id, title, content, created_at, updated_at FROM notes WHERE id = ?",
		id,
	).Scan(&note.ID, &note.Title, &note.Content, &note.CreatedAt, &note.UpdatedAt)
	if err != nil {
		return Note{}, err
	}
	return note, nil
}

func (s *Store) ListNotes(query string) ([]Note, error) {
	query = strings.TrimSpace(query)
	rows, err := s.db.Query(
		`SELECT id, title, content, created_at, updated_at
		 FROM notes
		 WHERE (? = '' OR title LIKE ? OR content LIKE ?)
		 ORDER BY updated_at DESC, id DESC`,
		query, "%"+query+"%", "%"+query+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()

	notes := make([]Note, 0)
	for rows.Next() {
		var note Note
		if err := rows.Scan(
			&note.ID, &note.Title, &note.Content, &note.CreatedAt, &note.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("read note: %w", err)
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate notes: %w", err)
	}
	return notes, nil
}

func (s *Store) UpdateNote(id int64, title, content string) error {
	_, err := s.db.Exec(
		"UPDATE notes SET title = ?, content = ?, updated_at = ? WHERE id = ?",
		strings.TrimSpace(title), content, time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	if err != nil {
		return fmt.Errorf("save note: %w", err)
	}
	return nil
}

func (s *Store) DeleteNote(id int64) error {
	photos, err := s.ListPhotos(id)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec("DELETE FROM notes WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete note: %w", err)
	}
	for _, photo := range photos {
		_ = os.Remove(s.PhotoPath(photo))
	}
	return nil
}

func (s *Store) AddPhoto(noteID int64, sourcePath string) (Attachment, error) {
	info, err := os.Stat(sourcePath)
	if err != nil {
		return Attachment{}, fmt.Errorf("read selected image: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Attachment{}, fmt.Errorf("selected item is not a regular file")
	}
	if info.Size() <= 0 || info.Size() > maxPhotoBytes {
		return Attachment{}, fmt.Errorf("image must be smaller than 20 MiB")
	}

	source, err := os.Open(sourcePath)
	if err != nil {
		return Attachment{}, fmt.Errorf("open selected image: %w", err)
	}
	defer source.Close()

	header := make([]byte, 512)
	n, readErr := source.Read(header)
	if readErr != nil && readErr != io.EOF {
		return Attachment{}, fmt.Errorf("inspect selected image: %w", readErr)
	}
	contentType := http.DetectContentType(header[:n])
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/gif":  ".gif",
		"image/webp": ".webp",
		"image/bmp":  ".bmp",
	}[contentType]
	if !ok {
		return Attachment{}, fmt.Errorf("unsupported image format: %s", contentType)
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return Attachment{}, fmt.Errorf("rewind selected image: %w", err)
	}

	subdir := filepath.Join("attachments", strconv.FormatInt(noteID, 10))
	absoluteDir := filepath.Join(s.dir, subdir)
	if err := os.MkdirAll(absoluteDir, 0o755); err != nil {
		return Attachment{}, fmt.Errorf("create attachment directory: %w", err)
	}

	filename := fmt.Sprintf("photo-%d%s", time.Now().UnixNano(), extension)
	relativePath := filepath.ToSlash(filepath.Join(subdir, filename))
	destinationPath := filepath.Join(s.dir, filepath.FromSlash(relativePath))

	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Attachment{}, fmt.Errorf("create photo copy: %w", err)
	}
	_, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil {
		_ = os.Remove(destinationPath)
		return Attachment{}, fmt.Errorf("copy photo: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destinationPath)
		return Attachment{}, fmt.Errorf("finish photo copy: %w", closeErr)
	}

	originalName := filepath.Base(sourcePath)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(
		`INSERT INTO attachments(note_id, relative_path, original_name, created_at)
		 VALUES(?, ?, ?, ?)`,
		noteID, relativePath, originalName, now,
	)
	if err != nil {
		_ = os.Remove(destinationPath)
		return Attachment{}, fmt.Errorf("save photo reference: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		_ = os.Remove(destinationPath)
		return Attachment{}, fmt.Errorf("read photo id: %w", err)
	}

	return Attachment{
		ID:           id,
		NoteID:       noteID,
		RelativePath: relativePath,
		OriginalName: originalName,
		CreatedAt:    now,
	}, nil
}

func (s *Store) ListPhotos(noteID int64) ([]Attachment, error) {
	rows, err := s.db.Query(
		`SELECT id, note_id, relative_path, original_name, created_at
		 FROM attachments WHERE note_id = ? ORDER BY id`,
		noteID,
	)
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	defer rows.Close()

	photos := make([]Attachment, 0)
	for rows.Next() {
		var photo Attachment
		if err := rows.Scan(
			&photo.ID, &photo.NoteID, &photo.RelativePath,
			&photo.OriginalName, &photo.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("read photo: %w", err)
		}
		photos = append(photos, photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate photos: %w", err)
	}
	return photos, nil
}

func (s *Store) PhotoPath(photo Attachment) string {
	if !filepath.IsLocal(filepath.FromSlash(photo.RelativePath)) {
		return ""
	}
	return filepath.Join(s.dir, filepath.FromSlash(photo.RelativePath))
}

func (s *Store) RemovePhoto(id int64) error {
	var relativePath string
	err := s.db.QueryRow(
		"SELECT relative_path FROM attachments WHERE id = ?", id,
	).Scan(&relativePath)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec("DELETE FROM attachments WHERE id = ?", id); err != nil {
		return fmt.Errorf("remove photo reference: %w", err)
	}
	if filepath.IsLocal(filepath.FromSlash(relativePath)) {
		_ = os.Remove(filepath.Join(s.dir, filepath.FromSlash(relativePath)))
	}
	return nil
}
