package outline

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/llm"
	"github.com/xiaomomini/inkflow-studio/internal/prompt"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

// ChatFunc matches llm.Chat and allows tests to inject a fake model.
type ChatFunc func(ctx context.Context, cfg config.Config, system, user string, maxTokens int) (string, error)

// Run generates an outline for an existing book that already has a setting,
// replaces its previous outline and marks the book as outline_done.
func Run(ctx context.Context, db *store.DB, cfg config.Config, title string, volumes, chapters int, chat ChatFunc) ([]Entry, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("outline: title is required")
	}
	if volumes <= 0 || chapters <= 0 {
		return nil, fmt.Errorf("outline: volumes and chapters must be positive")
	}
	if chat == nil {
		chat = llm.Chat
	}

	bookID, setting, err := findSetting(db, title)
	if err != nil {
		return nil, err
	}

	maxTokens := 400 + volumes*chapters*100
	content, err := chat(ctx, cfg, prompt.OutlineSystem, prompt.OutlineUser(title, setting, volumes, chapters), maxTokens)
	if err != nil {
		return nil, err
	}
	entries, err := ParseOutline(content, volumes*chapters)
	if err != nil {
		return nil, err
	}
	if err := save(db, bookID, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func findSetting(db *store.DB, title string) (int64, string, error) {
	var id int64
	var setting sql.NullString
	err := db.QueryRow(`SELECT id, setting FROM books WHERE title = ? ORDER BY id LIMIT 1`, title).Scan(&id, &setting)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", fmt.Errorf("outline: 先运行 inkflow setting（没有找到书名《%s》）", title)
	}
	if err != nil {
		return 0, "", fmt.Errorf("outline: find book: %w", err)
	}
	if !setting.Valid || strings.TrimSpace(setting.String) == "" {
		return 0, "", fmt.Errorf("outline: 先运行 inkflow setting（书名《%s》尚无设定）", title)
	}
	return id, setting.String, nil
}

func save(db *store.DB, bookID int64, entries []Entry) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("outline: begin: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM outlines WHERE book_id = ?`, bookID); err != nil {
		return fmt.Errorf("outline: clear previous outline: %w", err)
	}
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO outlines (book_id, volume, seq, title, summary) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("outline: prepare: %w", err)
	}
	defer stmt.Close()
	for _, e := range entries {
		if _, err := stmt.Exec(bookID, e.Volume, e.Seq, e.Title, e.Summary); err != nil {
			return fmt.Errorf("outline: insert: %w", err)
		}
	}
	if _, err := tx.Exec(`UPDATE books SET current_step = 'outline_done', status = 'outline_done' WHERE id = ?`, bookID); err != nil {
		return fmt.Errorf("outline: update book: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("outline: commit: %w", err)
	}
	return nil
}
