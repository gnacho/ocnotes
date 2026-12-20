package store

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
)

// legacySchema is the pre-multiuser schema (user_version 0): notes with no
// user column and settings keyed by a single key primary key, with default
// rows already present.
const legacySchema = `CREATE TABLE notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL DEFAULT 'New note',
    content TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT '',
    favorite INTEGER NOT NULL DEFAULT 0,
    modified INTEGER NOT NULL,
    etag TEXT NOT NULL
);
CREATE INDEX idx_notes_category ON notes(category);
CREATE INDEX idx_notes_favorite ON notes(favorite);
CREATE INDEX idx_notes_modified ON notes(modified);
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);
INSERT INTO settings (key, value) VALUES ('notesPath', 'Legacy');
INSERT INTO settings (key, value) VALUES ('fileSuffix', '.txt');`

func openRawDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db, path
}

func latestVersion(t *testing.T) int {
	t.Helper()
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		t.Fatalf("glob migrations: %v", err)
	}
	max := 0
	for _, f := range files {
		v, err := migrationVersion(f)
		if err != nil {
			t.Fatalf("migrationVersion(%s): %v", f, err)
		}
		if v > max {
			max = v
		}
	}
	return max
}

func TestFreshDatabaseReachesLatestVersion(t *testing.T) {
	s, err := Open(t.TempDir(), "", nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if v != latestVersion(t) {
		t.Fatalf("fresh user_version = %d, want %d", v, latestVersion(t))
	}
}

func TestSecondOpenIsNoOp(t *testing.T) {
	dir := t.TempDir()

	s1, err := Open(dir, "", nil)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	_ = s1.Close()

	before := backupFiles(t, dir)

	s2, err := Open(dir, "", nil)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer s2.Close()

	var v int
	if err := s2.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if v != latestVersion(t) {
		t.Fatalf("second open user_version = %d, want %d", v, latestVersion(t))
	}

	after := backupFiles(t, dir)
	if len(after) != len(before) {
		t.Fatalf("second Open took a backup; before=%d files after=%d files", len(before), len(after))
	}
}

// TestMigration003AddsNotesIndex applies the full migration chain to a raw
// database seeded with the historical 001 schema and asserts the notes_index
// table is created while the old notes/settings rows are left untouched (no
// backfill anymore).
func TestMigration003AddsNotesIndex(t *testing.T) {
	db, path := openRawDB(t)
	for _, stmt := range splitStatements(legacySchema) {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("apply legacy schema: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO notes (title, content, category, favorite, modified, etag) VALUES ('legacy', 'body', 'cat', 0, 1, '1')`); err != nil {
		t.Fatalf("insert legacy note: %v", err)
	}

	if err := migrate(db, path); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if v != latestVersion(t) {
		t.Fatalf("user_version = %d, want %d", v, latestVersion(t))
	}

	// notes_index now exists.
	var ddl string
	if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='notes_index'`).Scan(&ddl); err != nil {
		t.Fatalf("notes_index table missing: %v", err)
	}

	// Old notes and settings rows are left untouched.
	var notes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if notes != 1 {
		t.Fatalf("notes count = %d, want 1 (legacy row untouched)", notes)
	}
	var settings int
	if err := db.QueryRow(`SELECT COUNT(*) FROM settings`).Scan(&settings); err != nil {
		t.Fatalf("count settings: %v", err)
	}
	if settings != 2 {
		t.Fatalf("settings count = %d, want 2 (legacy rows untouched)", settings)
	}
}

func backupFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "notes.db.*.bak"))
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	return matches
}
