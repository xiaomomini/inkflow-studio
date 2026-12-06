package web

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xiaomomini/inkflow-studio/internal/config"
	"github.com/xiaomomini/inkflow-studio/internal/llm"
	"github.com/xiaomomini/inkflow-studio/internal/outline"
	"github.com/xiaomomini/inkflow-studio/internal/setting"
	"github.com/xiaomomini/inkflow-studio/internal/store"
	"github.com/xiaomomini/inkflow-studio/internal/write"
)

//go:embed assets/index.html assets/style.css assets/app.js
var assets embed.FS

type Book struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Genre        string `json:"genre"`
	CurrentStep  string `json:"current_step"`
	Status       string `json:"status"`
	OutlineCount int    `json:"outline_count"`
	ChapterCount int    `json:"chapter_count"`
	WordCount    int    `json:"word_count"`
}

type OutlineItem struct {
	Volume  int    `json:"volume"`
	Seq     int    `json:"seq"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

type ChapterItem struct {
	Seq       int    `json:"seq"`
	Title     string `json:"title"`
	WordCount int    `json:"word_count"`
	Status    string `json:"status"`
}

type Detail struct {
	Book     Book          `json:"book"`
	Setting  string        `json:"setting"`
	Outlines []OutlineItem `json:"outlines"`
	Chapters []ChapterItem `json:"chapters"`
}

type Chapter struct {
	Seq       int    `json:"seq"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	WordCount int    `json:"word_count"`
}

type Job struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Message string `json:"message"`
	Result  any    `json:"result"`
}

type configView struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	HasKey  bool   `json:"has_key"`
}

type Handler struct {
	db   *store.DB
	mux  *http.ServeMux
	jobs *jobManager
}

func NewHandler(db *store.DB, cfg config.Config) *Handler {
	db.SetMaxOpenConns(1)
	h := &Handler{db: db, mux: http.NewServeMux(), jobs: newJobManager(db, cfg)}

	h.mux.HandleFunc("GET /api/books", h.listBooks)
	h.mux.HandleFunc("POST /api/books", h.createBook)
	h.mux.HandleFunc("GET /api/books/{id}", h.getBook)
	h.mux.HandleFunc("POST /api/books/{id}/setting", h.startSetting)
	h.mux.HandleFunc("POST /api/books/{id}/outline", h.startOutline)
	h.mux.HandleFunc("POST /api/books/{id}/write", h.startWrite)
	h.mux.HandleFunc("GET /api/books/{id}/chapters/{seq}", h.getChapter)
	h.mux.HandleFunc("GET /api/jobs/{id}", h.getJob)
	h.mux.HandleFunc("GET /api/config", h.getConfig)
	h.mux.HandleFunc("POST /api/config", h.saveConfig)
	h.mux.HandleFunc("POST /api/config/test", h.testConfig)
	h.mux.HandleFunc("POST /api/config/models", h.listModels)
	h.mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, "style.css", "text/css; charset=utf-8")
	})
	h.mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, "app.js", "application/javascript; charset=utf-8")
	})
	h.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, "index.html", "text/html")
	})
	h.mux.HandleFunc("GET /api/", http.NotFound)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func serveAsset(w http.ResponseWriter, name, contentType string) {
	b, err := assets.ReadFile("assets/" + name)
	if err != nil {
		http.Error(w, "asset not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体无效: %w", err)
	}
	return nil
}

func parseID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("无效的 %s: %s", name, r.PathValue(name))
	}
	return id, nil
}

const bookColumns = `b.id, b.title, COALESCE(b.genre, ''), b.current_step, b.status,
	(SELECT COUNT(*) FROM outlines o WHERE o.book_id = b.id),
	(SELECT COUNT(*) FROM chapters c WHERE c.book_id = b.id),
	(SELECT COALESCE(SUM(c.word_count), 0) FROM chapters c WHERE c.book_id = b.id)`

func scanBook(scan func(...any) error) (Book, error) {
	var b Book
	err := scan(&b.ID, &b.Title, &b.Genre, &b.CurrentStep, &b.Status,
		&b.OutlineCount, &b.ChapterCount, &b.WordCount)
	return b, err
}

func (h *Handler) listBooks(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT ` + bookColumns + ` FROM books b ORDER BY b.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		b, err := scanBook(rows.Scan)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, books)
}

func (h *Handler) createBook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Genre string `json:"genre"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Genre = strings.TrimSpace(in.Genre)
	if in.Title == "" {
		writeError(w, http.StatusBadRequest, errors.New("书名不能为空"))
		return
	}

	res, err := h.db.Exec(`INSERT INTO books (title, genre, status, current_step)
		SELECT ?, ?, 'draft', 'topic' WHERE NOT EXISTS (SELECT 1 FROM books WHERE title = ?)`,
		in.Title, in.Genre, in.Title)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusConflict, fmt.Errorf("书名《%s》已存在", in.Title))
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) getBook(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var settingValue sql.NullString
	b, err := scanBook(func(dest ...any) error {
		return h.db.QueryRow(`SELECT `+bookColumns+`, COALESCE(b.setting, '') FROM books b WHERE b.id = ?`, id).
			Scan(append(dest, &settingValue)...)
	})
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	detail := Detail{
		Book:     b,
		Setting:  settingValue.String,
		Outlines: make([]OutlineItem, 0),
		Chapters: make([]ChapterItem, 0),
	}
	rows, err := h.db.Query(`SELECT volume, seq, COALESCE(title, ''), summary FROM outlines WHERE book_id = ? ORDER BY volume, seq`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for rows.Next() {
		var o OutlineItem
		if err := rows.Scan(&o.Volume, &o.Seq, &o.Title, &o.Summary); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		detail.Outlines = append(detail.Outlines, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rows.Close()

	rows, err = h.db.Query(`SELECT seq, COALESCE(title, ''), word_count, status FROM chapters WHERE book_id = ? ORDER BY seq`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for rows.Next() {
		var c ChapterItem
		if err := rows.Scan(&c.Seq, &c.Title, &c.WordCount, &c.Status); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		detail.Chapters = append(detail.Chapters, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	rows.Close()

	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) getChapter(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	seq, err := parseID(r, "seq")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var c Chapter
	err = h.db.QueryRow(`SELECT seq, COALESCE(title, ''), COALESCE(content, ''), word_count
		FROM chapters WHERE book_id = ? AND seq = ?`, id, seq).
		Scan(&c.Seq, &c.Title, &c.Content, &c.WordCount)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handler) bookMeta(w http.ResponseWriter, r *http.Request) (int64, string, string, bool) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return 0, "", "", false
	}
	var title, genre string
	err = h.db.QueryRow(`SELECT title, COALESCE(genre, '') FROM books WHERE id = ?`, id).Scan(&title, &genre)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return 0, "", "", false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return 0, "", "", false
	}
	return id, title, genre, true
}

func (h *Handler) startSetting(w http.ResponseWriter, r *http.Request) {
	_, title, genre, ok := h.bookMeta(w, r)
	if !ok {
		return
	}
	jobID := h.jobs.submit(func(ctx context.Context, db *store.DB, cfg config.Config) (any, error) {
		content, _, err := setting.Run(ctx, db, cfg, title, genre, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"content": content}, nil
	})
	writeJSON(w, http.StatusOK, map[string]string{"job_id": jobID})
}

func (h *Handler) startOutline(w http.ResponseWriter, r *http.Request) {
	_, title, _, ok := h.bookMeta(w, r)
	if !ok {
		return
	}
	var in struct {
		Volumes  int `json:"volumes"`
		Chapters int `json:"chapters"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Volumes <= 0 || in.Chapters <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("卷数和每卷章数必须为正数"))
		return
	}
	jobID := h.jobs.submit(func(ctx context.Context, db *store.DB, cfg config.Config) (any, error) {
		entries, err := outline.Run(ctx, db, cfg, title, in.Volumes, in.Chapters, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": len(entries)}, nil
	})
	writeJSON(w, http.StatusOK, map[string]string{"job_id": jobID})
}

func (h *Handler) startWrite(w http.ResponseWriter, r *http.Request) {
	_, title, _, ok := h.bookMeta(w, r)
	if !ok {
		return
	}
	var in struct {
		Chapters int `json:"chapters"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Chapters <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("章数必须为正数"))
		return
	}
	jobID := h.jobs.submit(func(ctx context.Context, db *store.DB, cfg config.Config) (any, error) {
		results, err := write.Run(ctx, db, cfg, title, in.Chapters, false, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": len(results)}, nil
	})
	writeJSON(w, http.StatusOK, map[string]string{"job_id": jobID})
}

func (h *Handler) getJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j, ok := h.jobs.get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (h *Handler) getConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, configView{
		BaseURL: cfg.BaseURL,
		Model:   cfg.Model,
		HasKey:  cfg.APIKey != "",
	})
}

func (h *Handler) saveConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string `json:"base_url"`
		Model   string `json:"model"`
		APIKey  string `json:"api_key"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	in.APIKey = strings.TrimSpace(in.APIKey)
	if !strings.HasPrefix(in.BaseURL, "http://") && !strings.HasPrefix(in.BaseURL, "https://") {
		writeError(w, http.StatusBadRequest, errors.New("base_url 必须以 http:// 或 https:// 开头"))
		return
	}

	cfg, err := config.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	cfg.BaseURL = in.BaseURL
	if in.Model != "" {
		cfg.Model = in.Model
	}
	if in.APIKey != "" {
		cfg.APIKey = in.APIKey
	}
	if err := config.Save(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) testConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string `json:"base_url"`
		Model   string `json:"model"`
		APIKey  string `json:"api_key"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": fmt.Sprintf("请求体无效: %v", err)})
		return
	}

	cfg, err := config.Load()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	in.APIKey = strings.TrimSpace(in.APIKey)
	if in.BaseURL != "" {
		cfg.BaseURL = in.BaseURL
	}
	if in.Model != "" {
		cfg.Model = in.Model
	}
	if in.APIKey != "" {
		cfg.APIKey = in.APIKey
	}
	if cfg.APIKey == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "未配置 API Key"})
		return
	}
	if !strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://") {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "base_url 必须以 http:// 或 https:// 开头"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	start := time.Now()
	_, err = llm.Chat(ctx, cfg, "", "ping", 8)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "latency_ms": latency})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "latency_ms": latency})
}

type modelInfo struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func (h *Handler) listModels(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": fmt.Sprintf("请求体无效: %v", err)})
		return
	}

	cfg, err := config.Load()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.APIKey = strings.TrimSpace(in.APIKey)
	if in.BaseURL != "" {
		cfg.BaseURL = in.BaseURL
	}
	if in.APIKey != "" {
		cfg.APIKey = in.APIKey
	}
	if !strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://") {
		writeError(w, http.StatusBadRequest, errors.New("base_url 必须以 http:// 或 https:// 开头"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(cfg.BaseURL, "/")+"/models", nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": fmt.Sprintf("上游返回 %d: %s", resp.StatusCode, firstRunes(string(body), 200)),
		})
		return
	}

	text := strings.TrimSpace(string(body))
	var entries []modelInfo
	if strings.HasPrefix(text, "[") {
		err = json.Unmarshal([]byte(text), &entries)
	} else {
		var wrapped struct {
			Data []modelInfo `json:"data"`
		}
		if err = json.Unmarshal([]byte(text), &wrapped); err == nil {
			entries = wrapped.Data
		}
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": fmt.Sprintf("解析模型列表失败: %v", firstRunes(err.Error(), 200)),
		})
		return
	}

	seen := make(map[string]bool, len(entries))
	models := make([]modelInfo, 0, len(entries))
	for _, m := range entries {
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		models = append(models, m)
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "models": models})
}

type queuedJob struct {
	job *Job
	run func(context.Context, *store.DB, config.Config) (any, error)
}

type jobManager struct {
	mu    sync.Mutex
	cond  *sync.Cond
	db    *store.DB
	cfg   config.Config
	jobs  map[string]*Job
	queue []*queuedJob
}

var jobSeq atomic.Uint64

func newJobManager(db *store.DB, cfg config.Config) *jobManager {
	m := &jobManager{db: db, cfg: cfg, jobs: make(map[string]*Job)}
	m.cond = sync.NewCond(&m.mu)
	go m.worker()
	return m
}

// jobConfig reloads the on-disk settings for every job. Before the first
// save, the config the server started with remains in effect.
func jobConfig(startup config.Config) (config.Config, error) {
	if !config.Exists() {
		return startup, nil
	}
	return config.Load()
}

func (m *jobManager) submit(run func(context.Context, *store.DB, config.Config) (any, error)) string {
	id := fmt.Sprintf("%x-%x", time.Now().UnixNano(), jobSeq.Add(1))
	j := &Job{ID: id, State: "running"}
	m.mu.Lock()
	m.jobs[id] = j
	m.queue = append(m.queue, &queuedJob{job: j, run: run})
	m.mu.Unlock()
	m.cond.Signal()
	return id
}

func (m *jobManager) get(id string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

func (m *jobManager) worker() {
	for {
		m.mu.Lock()
		for len(m.queue) == 0 {
			m.cond.Wait()
		}
		q := m.queue[0]
		m.queue = m.queue[1:]
		m.mu.Unlock()

		cfg, err := jobConfig(m.cfg)
		if err != nil {
			m.mu.Lock()
			q.job.State = "error"
			q.job.Message = err.Error()
			m.mu.Unlock()
			continue
		}

		result, err := q.run(context.Background(), m.db, cfg)

		m.mu.Lock()
		if err != nil {
			q.job.State = "error"
			q.job.Message = err.Error()
		} else {
			q.job.State = "done"
			q.job.Result = result
		}
		m.mu.Unlock()
	}
}
