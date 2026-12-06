package setting

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

func TestRunWritesSettingAndReusesBook(t *testing.T) {
	t.Setenv("INKFLOW_DB", filepath.Join(t.TempDir(), "inkflow.db"))

	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cfg := config.Default()
	fake := func(ctx context.Context, cfg config.Config, system, user string, maxTokens int) (string, error) {
		if !strings.Contains(user, "测试书") || !strings.Contains(user, "都市") {
			t.Errorf("user prompt = %q", user)
		}
		return "【世界观】一段\n【主角】一段\n【金手指】一段\n【开篇冲突】一段", nil
	}

	content, created, err := Run(context.Background(), db, cfg, "测试书", "都市", fake)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected book to be created")
	}

	var id int64
	var title, genre, status, step, setting string
	err = db.QueryRow(`SELECT id, title, genre, status, current_step, setting FROM books WHERE title = ?`, "测试书").
		Scan(&id, &title, &genre, &status, &step, &setting)
	if err != nil {
		t.Fatal(err)
	}
	if setting != content {
		t.Fatalf("setting = %q, want %q", setting, content)
	}
	if status != "setting_done" || step != "setting_done" {
		t.Fatalf("status = %q, step = %q", status, step)
	}

	content2, created2, err := Run(context.Background(), db, cfg, "测试书", "都市", fake)
	if err != nil {
		t.Fatal(err)
	}
	if created2 {
		t.Fatal("expected existing book to be reused")
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM books WHERE title = ?`, "测试书").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("books = %d, want 1", count)
	}

	var setting2 string
	if err := db.QueryRow(`SELECT setting FROM books WHERE id = ?`, id).Scan(&setting2); err != nil {
		t.Fatal(err)
	}
	if setting2 != content2 {
		t.Fatalf("setting after rerun = %q, want %q", setting2, content2)
	}
}
