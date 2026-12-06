package setting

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

const maxTokens = 2000

// ChatFunc matches llm.Chat and allows tests to inject a fake model.
type ChatFunc func(ctx context.Context, cfg config.Config, system, user string, maxTokens int) (string, error)

// Run generates a setting for title and persists it. The book is created when
// the title does not exist yet; an existing book is reused.
func Run(ctx context.Context, db *store.DB, cfg config.Config, title, genre string, chat ChatFunc) (string, bool, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", false, fmt.Errorf("setting: title is required")
	}
	if chat == nil {
		chat = llm.Chat
	}

	bookID, created, err := ensureBook(db, title, genre)
	if err != nil {
		return "", false, err
	}

	content, err := chat(ctx, cfg, prompt.SettingSystem, prompt.SettingUser(title, genre), maxTokens)
	if err != nil {
		return "", created, err
	}
	if strings.TrimSpace(content) == "" {
		return "", created, fmt.Errorf("setting: model returned empty content")
	}

	if _, err := db.Exec(
		`UPDATE books SET setting = ?, current_step = 'setting_done', status = 'setting_done' WHERE id = ?`,
		content, bookID,
	); err != nil {
		return "", created, fmt.Errorf("setting: save: %w", err)
	}

	return content, created, nil
}

func ensureBook(db *store.DB, title, genre string) (int64, bool, error) {
	var id int64
	err := db.QueryRow(`SELECT id FROM books WHERE title = ? ORDER BY id LIMIT 1`, title).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("setting: find book: %w", err)
	}

	result, err := db.Exec(
		`INSERT INTO books (title, genre, status, current_step) VALUES (?, ?, 'draft', 'setting')`,
		title, genre,
	)
	if err != nil {
		return 0, false, fmt.Errorf("setting: create book: %w", err)
	}
	id, err = result.LastInsertId()
	if err != nil {
		return 0, false, fmt.Errorf("setting: create book id: %w", err)
	}
	return id, true, nil
}
