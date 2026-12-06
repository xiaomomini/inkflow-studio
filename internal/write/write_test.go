package write

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/chapter"
	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

const testSetting = "【世界观】修表铺开在旧城区。【主角】小陈会修表。【金手指】怀表夹层藏单据。【开篇冲突】怪客上门。"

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

func seedBook(t *testing.T, db *store.DB, title, setting string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO books (title, genre, setting, status, current_step) VALUES (?, ?, ?, ?, ?)`,
		title, "都市", setting, "outline_done", "outline_done")
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	entries := [][4]any{
		{2, 1, "旧单据上的地址", "两人按地址找到废弃厂房"},
		{1, 2, "深夜的敲门声", "神秘女子拿着同款怀表上门"},
		{1, 1, "修表铺来了个怪客", "主角发现怀表夹层里的旧单据"},
	}
	for _, e := range entries {
		if _, err := db.Exec(`INSERT INTO outlines (book_id, volume, seq, title, summary) VALUES (?, ?, ?, ?, ?)`,
			id, e[0], e[1], e[2], e[3]); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

type fakeLLM struct {
	mu      sync.Mutex
	bodies  []string
	prompts []string
	systems []string
	calls   int
}

func (f *fakeLLM) handle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			f.systems = append(f.systems, m.Content)
		case "user":
			f.prompts = append(f.prompts, m.Content)
		}
	}
	idx := f.calls
	f.calls++
	f.mu.Unlock()

	body := f.bodies[len(f.bodies)-1]
	if idx < len(f.bodies) {
		body = f.bodies[idx]
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"content": body}}},
	})
}

func (f *fakeLLM) setBodies(bodies ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bodies = bodies
}

func (f *fakeLLM) seen() (int, []string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, append([]string(nil), f.prompts...), append([]string(nil), f.systems...)
}

func body(paragraph, marker string) string {
	return "```markdown\n第一章 示例标题\n" + strings.Repeat(paragraph, 30) + "\n" + marker + "\n```"
}

func readChapters(t *testing.T, db *store.DB, bookID int64) ([]int, map[int]string) {
	t.Helper()
	rows, err := db.Query(`SELECT seq, title, content, status, word_count FROM chapters WHERE book_id = ? ORDER BY seq`, bookID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var seqs []int
	contents := make(map[int]string)
	for rows.Next() {
		var seq, words int
		var title, content, status string
		if err := rows.Scan(&seq, &title, &content, &status, &words); err != nil {
			t.Fatal(err)
		}
		if status != "draft" || words != chapter.WordCount(content) || strings.Contains(content, "```") {
			t.Fatalf("seq %d: status=%q words=%d content=%q", seq, status, words, content)
		}
		seqs = append(seqs, seq)
		contents[seq] = content
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return seqs, contents
}

func TestRunGeneratesSkipsAndForces(t *testing.T) {
	db := newTestDB(t)
	bookID := seedBook(t, db, "测试书", testSetting)

	p1 := "他推开门，柜台后的老人抬起头，墙上挂钟指向十一点，桌上摆着一块旧怀表。"
	p2 := "巷口的路灯坏了一盏，她撑着伞站在雨里，手里攥着与柜台同款的怀表。"
	m1 := "钩子一：抽屉里有1998年的车票。"
	m2 := "钩子二：门口停着黑色轿车。"
	fake := &fakeLLM{bodies: []string{body(p1, m1), body(p2, m2)}}
	srv := httptest.NewServer(http.HandlerFunc(fake.handle))
	defer srv.Close()
	cfg := config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}

	results, err := Run(context.Background(), db, cfg, "测试书", 2, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Seq != 1 || results[1].Seq != 2 {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Title != "修表铺来了个怪客" || results[1].Title != "深夜的敲门声" {
		t.Fatalf("titles = %q, %q", results[0].Title, results[1].Title)
	}

	seqs, contents := readChapters(t, db, bookID)
	if len(seqs) != 2 || seqs[0] != 1 || seqs[1] != 2 {
		t.Fatalf("seqs = %v", seqs)
	}
	if !strings.Contains(contents[1], p1) || !strings.Contains(contents[1], m1) ||
		!strings.Contains(contents[2], p2) || !strings.Contains(contents[2], m2) {
		t.Fatalf("contents = %q / %q", contents[1], contents[2])
	}

	calls, prompts, systems := fake.seen()
	if calls != 2 || len(prompts) != 2 || len(systems) != 2 {
		t.Fatalf("calls = %d, prompts = %d, systems = %d", calls, len(prompts), len(systems))
	}
	if !strings.Contains(systems[0], "第三人称限知视角") {
		t.Fatalf("system = %q", systems[0])
	}
	for _, want := range []string{"测试书", "都市", testSetting, "第 1 章", "修表铺来了个怪客", "主角发现怀表夹层里的旧单据"} {
		if !strings.Contains(prompts[0], want) {
			t.Fatalf("first prompt missing %q: %q", want, prompts[0])
		}
	}
	if strings.Contains(prompts[0], m1) {
		t.Fatalf("first prompt should have empty prev tail: %q", prompts[0])
	}
	_, after, ok := strings.Cut(prompts[0], "上一章结尾：\n")
	if !ok {
		t.Fatalf("first prompt has no prev tail section: %q", prompts[0])
	}
	prevTail, _, ok := strings.Cut(after, "\n\n请按系统要求")
	if !ok || strings.TrimSpace(prevTail) != "" {
		t.Fatalf("first prev tail = %q", prevTail)
	}
	if !strings.Contains(prompts[1], m1) || !strings.Contains(prompts[1], "第 2 章") || !strings.Contains(prompts[1], "深夜的敲门声") {
		t.Fatalf("second prompt = %q", prompts[1])
	}

	var step, status string
	if err := db.QueryRow(`SELECT current_step, status FROM books WHERE id = ?`, bookID).Scan(&step, &status); err != nil {
		t.Fatal(err)
	}
	if step != "writing" || status != "writing" {
		t.Fatalf("step = %q, status = %q", step, status)
	}

	results, err = Run(context.Background(), db, cfg, "测试书", 2, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("rerun generated %d chapters", len(results))
	}
	callsAfter, _, _ := fake.seen()
	if callsAfter != calls {
		t.Fatalf("rerun called model %d times, want %d", callsAfter-calls, 0)
	}
	seqs, _ = readChapters(t, db, bookID)
	if len(seqs) != 2 {
		t.Fatalf("rerun chapters = %v", seqs)
	}

	pf := "柜台上多出一张泛黄照片，背面写着1997年的旧门牌号，老人说这片街区早就拆了，新的住户至今没人敢搬进去。"
	mf := "强制钩子：照片背后写着新的门牌号。"
	fake.setBodies(body(pf, mf))
	results, err = Run(context.Background(), db, cfg, "测试书", 1, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Seq != 1 {
		t.Fatalf("force results = %+v", results)
	}
	seqs, contents = readChapters(t, db, bookID)
	if len(seqs) != 2 || !strings.Contains(contents[1], pf) || !strings.Contains(contents[2], p2) {
		t.Fatalf("force chapters = %v, content1 = %q", seqs, contents[1])
	}
	callsForce, _, _ := fake.seen()
	if callsForce != calls+1 {
		t.Fatalf("force calls = %d, want %d", callsForce, calls+1)
	}
}

func TestRunRequiresSetting(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.Exec(`INSERT INTO books (title) VALUES (?)`, "无设定书"); err != nil {
		t.Fatal(err)
	}
	fake := &fakeLLM{bodies: []string{body("正文内容。", "钩子。")}}
	srv := httptest.NewServer(http.HandlerFunc(fake.handle))
	defer srv.Close()
	cfg := config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}

	for _, title := range []string{"无设定书", "不存在的书"} {
		_, err := Run(context.Background(), db, cfg, title, 2, false, nil)
		if err == nil || !strings.Contains(err.Error(), "先运行 inkflow setting") {
			t.Fatalf("title %q: err = %v", title, err)
		}
	}
	calls, _, _ := fake.seen()
	if calls != 0 {
		t.Fatalf("model called %d times without setting", calls)
	}
}

func TestRunKeepsEarlierChaptersWhenOneIsTooShort(t *testing.T) {
	db := newTestDB(t)
	bookID := seedBook(t, db, "测试书", testSetting)

	p1 := "他推开门，柜台后的老人抬起头，墙上挂钟指向十一点，桌上摆着一块旧怀表。"
	fake := &fakeLLM{bodies: []string{body(p1, "钩子。"), "太短了"}}
	srv := httptest.NewServer(http.HandlerFunc(fake.handle))
	defer srv.Close()
	cfg := config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}

	results, err := Run(context.Background(), db, cfg, "测试书", 3, false, nil)
	if err == nil || !strings.Contains(err.Error(), "800") {
		t.Fatalf("err = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %+v", results)
	}
	seqs, contents := readChapters(t, db, bookID)
	if len(seqs) != 1 || seqs[0] != 1 || !strings.Contains(contents[1], p1) {
		t.Fatalf("chapters = %v, content = %q", seqs, contents[1])
	}
}
