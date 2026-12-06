package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateAddsSettingColumnIdempotently(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`CREATE TABLE books (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		genre TEXT,
		status TEXT NOT NULL DEFAULT 'draft',
		current_step TEXT NOT NULL DEFAULT 'topic',
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO books (title) VALUES (?)`, "old book"); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := migrate(db); err != nil {
			t.Fatalf("migrate run %d: %v", i+1, err)
		}
	}

	ok, err := hasColumn(db, "books", "setting")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("setting column was not added")
	}

	var title string
	if err := db.QueryRow(`SELECT title FROM books`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "old book" {
		t.Fatalf("title = %q", title)
	}
}

func TestOpenMigratesOldDBWithOutlinesTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE books (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		genre TEXT,
		status TEXT NOT NULL DEFAULT 'draft',
		current_step TEXT NOT NULL DEFAULT 'topic',
		setting TEXT,
		created_at TEXT NOT NULL DEFAULT (datetime('now'))
	)`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("INKFLOW_DB", path)
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'outlines'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 1 {
		t.Fatalf("outlines tables = %d, want 1", tables)
	}
	var indexes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'sqlite_autoindex_outlines_1'`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 1 {
		t.Fatalf("outlines unique index = %d, want 1", indexes)
	}
}

func TestOpenEnablesCascadeDelete(t *testing.T) {
	t.Setenv("INKFLOW_DB", filepath.Join(t.TempDir(), "inkflow.db"))

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var foreignKeys int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	result, err := db.Exec("INSERT INTO books (title) VALUES (?)", "cascade test")
	if err != nil {
		t.Fatal(err)
	}
	bookID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO chapters (book_id, seq, title) VALUES (?, ?, ?)", bookID, 1, "chapter"); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec("DELETE FROM books WHERE id = ?", bookID); err != nil {
		t.Fatal(err)
	}

	var chapters int
	if err := db.QueryRow("SELECT COUNT(*) FROM chapters WHERE book_id = ?", bookID).Scan(&chapters); err != nil {
		t.Fatal(err)
	}
	if chapters != 0 {
		t.Fatalf("chapters after book delete = %d, want 0", chapters)
	}
}
