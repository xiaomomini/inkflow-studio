package store

import (
	"path/filepath"
	"testing"
)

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
