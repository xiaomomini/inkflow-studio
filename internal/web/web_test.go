package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/store"
)

func testHandler(t *testing.T, cfg config.Config) *Handler {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("INKFLOW_DB", filepath.Join(t.TempDir(), "inkflow.db"))
	for _, key := range []string{"INKFLOW_BASE_URL", "INKFLOW_API_KEY", "INKFLOW_MODEL"} {
		old, ok := os.LookupEnv(key)
		os.Unsetenv(key)
		t.Cleanup(func() {
			if ok {
				os.Setenv(key, old)
			} else {
				os.Unsetenv(key)
			}
		})
	}
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewHandler(db, cfg)
}

func call(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func createBook(t *testing.T, h http.Handler, title, genre string) int64 {
	t.Helper()
	w := call(t, h, http.MethodPost, "/api/books", fmt.Sprintf(`{"title":%q,"genre":%q}`, title, genre))
	if w.Code != http.StatusOK {
		t.Fatalf("create book status = %d, body = %s", w.Code, w.Body.String())
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.ID <= 0 {
		t.Fatalf("book id = %d", out.ID)
	}
	return out.ID
}

func submitJob(t *testing.T, h http.Handler, path, body string) string {
	t.Helper()
	w := call(t, h, http.MethodPost, path, body)
	if w.Code != http.StatusOK {
		t.Fatalf("POST %s status = %d, body = %s", path, w.Code, w.Body.String())
	}
	var out struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.JobID == "" {
		t.Fatalf("no job_id in %s", w.Body.String())
	}
	return out.JobID
}

func waitJob(t *testing.T, h http.Handler, id string) Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		w := call(t, h, http.MethodGet, "/api/jobs/"+id, "")
		if w.Code != http.StatusOK {
			t.Fatalf("job status = %d, body = %s", w.Code, w.Body.String())
		}
		var j Job
		if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
			t.Fatal(err)
		}
		if j.State == "done" || j.State == "error" {
			return j
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s timed out in state %q", id, j.State)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func getDetail(t *testing.T, h http.Handler, id int64) Detail {
	t.Helper()
	w := call(t, h, http.MethodGet, fmt.Sprintf("/api/books/%d", id), "")
	if w.Code != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", w.Code, w.Body.String())
	}
	var d Detail
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestBooksAPIListsCreatesAndRejectsDuplicate(t *testing.T) {
	h := testHandler(t, config.Default())

	w := call(t, h, http.MethodGet, "/api/books", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d", w.Code)
	}
	var books []Book
	if err := json.Unmarshal(w.Body.Bytes(), &books); err != nil {
		t.Fatal(err)
	}
	if len(books) != 0 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("empty list = %s", w.Body.String())
	}

	id := createBook(t, h, "测试书", "都市")
	w = call(t, h, http.MethodPost, "/api/books", `{"title":"测试书","genre":"玄幻"}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, body = %s", w.Code, w.Body.String())
	}

	w = call(t, h, http.MethodGet, "/api/books", "")
	books = nil
	if err := json.Unmarshal(w.Body.Bytes(), &books); err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 {
		t.Fatalf("books = %d, want 1", len(books))
	}
	b := books[0]
	if b.ID != id || b.Title != "测试书" || b.Genre != "都市" || b.CurrentStep != "topic" {
		t.Fatalf("book = %+v", b)
	}
	if b.OutlineCount != 0 || b.ChapterCount != 0 || b.WordCount != 0 {
		t.Fatalf("book counts = %+v", b)
	}

	d := getDetail(t, h, id)
	if d.Book.ID != id || d.Setting != "" || d.Outlines == nil || d.Chapters == nil {
		t.Fatalf("detail = %+v", d)
	}
	if len(d.Outlines) != 0 || len(d.Chapters) != 0 {
		t.Fatalf("detail has unexpected rows: %+v", d)
	}
}

func TestSettingJobWithFakeLLM(t *testing.T) {
	const content = "【世界观】一段\n【主角】一段\n【金手指】一段\n【开篇冲突】一段"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		if len(req.Messages) < 2 || !strings.Contains(req.Messages[1].Content, "测试书") {
			t.Errorf("user prompt = %+v", req.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, content)
	}))
	t.Cleanup(fake.Close)

	cfg := config.Config{BaseURL: fake.URL, Model: "fake-model"}
	h := testHandler(t, cfg)
	id := createBook(t, h, "测试书", "都市")

	jobID := submitJob(t, h, fmt.Sprintf("/api/books/%d/setting", id), "{}")
	j := waitJob(t, h, jobID)
	fake.Close()
	if j.State != "done" || j.Message != "" {
		t.Fatalf("job = %+v", j)
	}

	d := getDetail(t, h, id)
	if d.Book.CurrentStep != "setting_done" || d.Book.Status != "setting_done" {
		t.Fatalf("step = %q, status = %q", d.Book.CurrentStep, d.Book.Status)
	}
	if d.Setting != content {
		t.Fatalf("setting = %q, want %q", d.Setting, content)
	}

	w := call(t, h, http.MethodGet, "/api/jobs/does-not-exist", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown job status = %d", w.Code)
	}
}

func TestStaticAssets(t *testing.T) {
	h := testHandler(t, config.Default())

	w := call(t, h, http.MethodGet, "/", "")
	if w.Code != http.StatusOK {
		t.Fatalf("index status = %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html" {
		t.Fatalf("index Content-Type = %q", ct)
	}
	if !strings.Contains(w.Body.String(), `<meta charset="utf-8">`) {
		t.Fatal("index is missing charset meta")
	}

	for _, tc := range []struct{ path, prefix string }{
		{"/style.css", "text/css"},
		{"/app.js", "application/javascript"},
	} {
		w = call(t, h, http.MethodGet, tc.path, "")
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s status = %d, len = %d", tc.path, w.Code, w.Body.Len())
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, tc.prefix) {
			t.Fatalf("%s Content-Type = %q", tc.path, ct)
		}
	}
}

func TestJobsRunSeriallyThroughFullPipeline(t *testing.T) {
	const settingText = "【世界观】一段\n【主角】一段\n【金手指】一段\n【开篇冲突】一段"
	const outlineText = "1|1|怪客|怀表夹层里的旧单据\n1|2|敲门声|深夜有人敲门"
	chapterText := strings.Repeat("字", 900)

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
			t.Errorf("bad request: %v", err)
			return
		}
		system := req.Messages[0].Content
		answer := ""
		switch {
		case strings.Contains(system, "开篇设定"):
			answer = settingText
		case strings.Contains(system, "逐章大纲"):
			answer = outlineText
		case strings.Contains(system, "按大纲写章节正文"):
			answer = chapterText
		default:
			t.Errorf("unexpected system prompt: %q", system)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	t.Cleanup(fake.Close)

	h := testHandler(t, config.Config{BaseURL: fake.URL, Model: "fake-model"})
	id := createBook(t, h, "连载书", "悬疑")

	settingJob := submitJob(t, h, fmt.Sprintf("/api/books/%d/setting", id), "{}")
	outlineJob := submitJob(t, h, fmt.Sprintf("/api/books/%d/outline", id), `{"volumes":1,"chapters":2}`)
	writeJob := submitJob(t, h, fmt.Sprintf("/api/books/%d/write", id), `{"chapters":2}`)

	for _, jobID := range []string{settingJob, outlineJob, writeJob} {
		j := waitJob(t, h, jobID)
		if j.State != "done" {
			t.Fatalf("job %s = %+v", jobID, j)
		}
	}
	fake.Close()

	d := getDetail(t, h, id)
	if d.Book.CurrentStep != "writing" {
		t.Fatalf("step = %q, want writing", d.Book.CurrentStep)
	}
	if len(d.Outlines) != 2 || len(d.Chapters) != 2 {
		t.Fatalf("outlines = %d, chapters = %d", len(d.Outlines), len(d.Chapters))
	}
	if d.Book.WordCount != 1800 {
		t.Fatalf("word count = %d, want 1800", d.Book.WordCount)
	}

	w := call(t, h, http.MethodGet, fmt.Sprintf("/api/books/%d/chapters/1", id), "")
	if w.Code != http.StatusOK {
		t.Fatalf("chapter status = %d", w.Code)
	}
	var c Chapter
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c.Seq != 1 || c.Title != "怪客" || c.Content != chapterText || c.WordCount != 900 {
		t.Fatalf("chapter = %+v", c)
	}

	w = call(t, h, http.MethodGet, fmt.Sprintf("/api/books/%d/chapters/99", id), "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing chapter status = %d", w.Code)
	}
}

func TestJobErrorIsReported(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "upstream exploded")
	}))
	t.Cleanup(fake.Close)

	h := testHandler(t, config.Config{BaseURL: fake.URL, Model: "fake-model"})
	id := createBook(t, h, "失败书", "都市")
	j := waitJob(t, h, submitJob(t, h, fmt.Sprintf("/api/books/%d/setting", id), "{}"))
	fake.Close()
	if j.State != "error" || !strings.Contains(j.Message, "500") {
		t.Fatalf("job = %+v", j)
	}
	if d := getDetail(t, h, id); d.Book.CurrentStep != "topic" {
		t.Fatalf("step after failure = %q", d.Book.CurrentStep)
	}
}
