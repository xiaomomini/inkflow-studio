package outline

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

const fakeText = `1|1|修表铺来了个怪客|主角发现怀表夹层里的旧单据
1|2|深夜的敲门声|神秘女子拿着同款怀表上门
2|1|旧单据上的地址|两人按地址找到废弃厂房
2|2|厂房里的账本|账本记录着二十年前的交易`

func newTestDB(t *testing.T) *store.DB {
	t.Helper()
	t.Setenv("INKFLOW_DB", filepath.Join(t.TempDir(), "inkflow.db"))
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRunWritesOutlineAndClearsOldRows(t *testing.T) {
	db := newTestDB(t)

	result, err := db.Exec(`INSERT INTO books (title, setting, status, current_step) VALUES (?, ?, ?, ?)`,
		"测试书", "【世界观】修表铺\n【主角】小陈", "setting_done", "setting_done")
	if err != nil {
		t.Fatal(err)
	}
	bookID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO outlines (book_id, volume, seq, title, summary) VALUES (?, ?, ?, ?, ?)`,
		bookID, 9, 9, "旧大纲", "旧要点"); err != nil {
		t.Fatal(err)
	}

	var promptSeen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		for _, m := range req.Messages {
			if m.Role == "user" {
				promptSeen = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": fakeText}}},
		})
	}))
	defer srv.Close()

	cfg := config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}
	entries, err := Run(context.Background(), db, cfg, "测试书", 2, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("entries = %d, want 4", len(entries))
	}
	if !strings.Contains(promptSeen, "测试书") || !strings.Contains(promptSeen, "【世界观】修表铺") || !strings.Contains(promptSeen, "共 4 行") {
		t.Fatalf("user prompt = %q", promptSeen)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM outlines WHERE book_id = ?`, bookID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Fatalf("outlines = %d, want 4", count)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM outlines WHERE book_id = ? AND volume = 9`, bookID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("stale outlines = %d, want 0", count)
	}

	var step, status string
	if err := db.QueryRow(`SELECT current_step, status FROM books WHERE id = ?`, bookID).Scan(&step, &status); err != nil {
		t.Fatal(err)
	}
	if step != "outline_done" || status != "outline_done" {
		t.Fatalf("step = %q, status = %q", step, status)
	}

	entries, err = Run(context.Background(), db, cfg, "测试书", 2, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("rerun entries = %d, want 4", len(entries))
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM outlines WHERE book_id = ?`, bookID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Fatalf("outlines after rerun = %d, want 4", count)
	}
}

func TestRunRequiresSetting(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.Exec(`INSERT INTO books (title) VALUES (?)`, "无设定书"); err != nil {
		t.Fatal(err)
	}

	called := false
	chat := func(ctx context.Context, cfg config.Config, system, user string, maxTokens int) (string, error) {
		called = true
		return fakeText, nil
	}

	for _, title := range []string{"无设定书", "不存在的书"} {
		_, err := Run(context.Background(), db, config.Default(), title, 2, 2, chat)
		if err == nil || !strings.Contains(err.Error(), "先运行 inkflow setting") {
			t.Fatalf("title %q: err = %v", title, err)
		}
	}
	if called {
		t.Fatal("model was called without a setting")
	}
}
