package write

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/xiaomomini/inkflow-studio/internal/chapter"
	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/llm"
	"github.com/xiaomomini/inkflow-studio/internal/outline"
	"github.com/xiaomomini/inkflow-studio/internal/prompt"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

const (
	maxTokens   = 4000
	minWords    = 800
	prevTailLen = 600
)

// ChatFunc matches llm.Chat and allows tests to inject a fake model.
type ChatFunc func(ctx context.Context, cfg config.Config, system, user string, maxTokens int) (string, error)

// Result is one generated chapter ready to print.
type Result struct {
	Seq       int
	Title     string
	WordCount int
}

// Run generates the first chapters positions of the book's outline. Chapters
// that already have content are skipped unless force is set, so rerunning is
// idempotent. Each chapter is saved as soon as it passes validation, so earlier
// work survives a later error.
func Run(ctx context.Context, db *store.DB, cfg config.Config, title string, chapters int, force bool, chat ChatFunc) ([]Result, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("write: title is required")
	}
	if chapters <= 0 {
		return nil, fmt.Errorf("write: chapters must be positive")
	}
	if chat == nil {
		chat = llm.Chat
	}

	bookID, genre, setting, err := findBook(db, title)
	if err != nil {
		return nil, err
	}
	entries, err := loadEntries(db, bookID)
	if err != nil {
		return nil, err
	}
	existing, err := loadExisting(db, bookID)
	if err != nil {
		return nil, err
	}

	results := make([]Result, 0, chapters)
	prev := ""
	for i, e := range entries {
		seq := i + 1
		if seq > chapters {
			break
		}
		if old := existing[seq]; !force && strings.TrimSpace(old) != "" {
			prev = tail(old)
			continue
		}

		content, err := chat(ctx, cfg, prompt.WriteSystem,
			prompt.WriteUser(title, genre, setting, seq, e.Title, e.Summary, prev), maxTokens)
		if err != nil {
			return results, fmt.Errorf("write: 第 %d 章生成失败: %w", seq, err)
		}
		cleaned := chapter.Clean(content)
		words := chapter.WordCount(cleaned)
		if words < minWords {
			return results, fmt.Errorf("write: 第 %d 章正文 %d 字，少于 %d 字，未落库", seq, words, minWords)
		}
		if err := saveChapter(db, bookID, seq, e.Title, cleaned, words); err != nil {
			return results, fmt.Errorf("write: 第 %d 章落库失败: %w", seq, err)
		}

		results = append(results, Result{Seq: seq, Title: e.Title, WordCount: words})
		prev = tail(cleaned)
		existing[seq] = cleaned
	}

	if _, err := db.Exec(`UPDATE books SET current_step = 'writing', status = 'writing' WHERE id = ?`, bookID); err != nil {
		return results, fmt.Errorf("write: update book: %w", err)
	}
	return results, nil
}

func findBook(db *store.DB, title string) (int64, string, string, error) {
	var id int64
	var genre string
	var setting sql.NullString
	err := db.QueryRow(`SELECT id, COALESCE(genre, ''), setting FROM books WHERE title = ? ORDER BY id LIMIT 1`, title).
		Scan(&id, &genre, &setting)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", "", fmt.Errorf("write: 先运行 inkflow setting（没有找到书名《%s》）", title)
	}
	if err != nil {
		return 0, "", "", fmt.Errorf("write: find book: %w", err)
	}
	if !setting.Valid || strings.TrimSpace(setting.String) == "" {
		return 0, "", "", fmt.Errorf("write: 先运行 inkflow setting（书名《%s》尚无设定）", title)
	}
	return id, genre, setting.String, nil
}

func loadEntries(db *store.DB, bookID int64) ([]outline.Entry, error) {
	rows, err := db.Query(`SELECT volume, seq, title, summary FROM outlines WHERE book_id = ? ORDER BY volume, seq`, bookID)
	if err != nil {
		return nil, fmt.Errorf("write: load outlines: %w", err)
	}
	defer rows.Close()

	var entries []outline.Entry
	for rows.Next() {
		var e outline.Entry
		var title sql.NullString
		if err := rows.Scan(&e.Volume, &e.Seq, &title, &e.Summary); err != nil {
			return nil, fmt.Errorf("write: scan outline: %w", err)
		}
		e.Title = title.String
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("write: read outlines: %w", err)
	}
	return entries, nil
}

func loadExisting(db *store.DB, bookID int64) (map[int]string, error) {
	rows, err := db.Query(`SELECT seq, COALESCE(content, '') FROM chapters WHERE book_id = ?`, bookID)
	if err != nil {
		return nil, fmt.Errorf("write: load chapters: %w", err)
	}
	defer rows.Close()

	content := make(map[int]string)
	for rows.Next() {
		var seq int
		var body string
		if err := rows.Scan(&seq, &body); err != nil {
			return nil, fmt.Errorf("write: scan chapter: %w", err)
		}
		content[seq] = body
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("write: read chapters: %w", err)
	}
	return content, nil
}

func tail(s string) string {
	r := []rune(s)
	if len(r) > prevTailLen {
		return string(r[len(r)-prevTailLen:])
	}
	return s
}

func saveChapter(db *store.DB, bookID int64, seq int, title, content string, words int) error {
	res, err := db.Exec(`UPDATE chapters SET title = ?, content = ?, status = 'draft', word_count = ?
		WHERE book_id = ? AND seq = ?`, title, content, words, bookID, seq)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err = db.Exec(`INSERT INTO chapters (book_id, seq, title, content, status, word_count)
		VALUES (?, ?, ?, ?, 'draft', ?)`, bookID, seq, title, content, words)
	return err
}
