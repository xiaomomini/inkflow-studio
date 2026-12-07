package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/config"
)

func TestGetConfigDoesNotLeakKey(t *testing.T) {
	h := testHandler(t, config.Default())
	const secret = "sk-topsecret-dont-leak"
	if err := config.Save(config.Config{BaseURL: "https://one.example/v1", Model: "m1", APIKey: secret}); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodGet, "/api/config", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("api key leaked: %s", w.Body.String())
	}
	var out configView
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.BaseURL != "https://one.example/v1" || out.Model != "m1" || !out.HasKey {
		t.Fatalf("config view = %+v", out)
	}
}

func TestGetConfigWithNoKey(t *testing.T) {
	h := testHandler(t, config.Default())

	w := call(t, h, http.MethodGet, "/api/config", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var out configView
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.HasKey || out.BaseURL != config.Default().BaseURL {
		t.Fatalf("config view = %+v", out)
	}
}

func TestPostConfigKeepsExistingKeyWhenEmpty(t *testing.T) {
	h := testHandler(t, config.Default())
	const secret = "sk-keep-me"
	if err := config.Save(config.Config{BaseURL: "https://old.example/v1", Model: "old-model", APIKey: secret}); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodPost, "/api/config",
		`{"base_url":"https://new.example/v1","model":"new-model","api_key":""}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var ack struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ack); err != nil {
		t.Fatal(err)
	}
	if !ack.OK {
		t.Fatalf("ack = %+v", ack)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://new.example/v1" || cfg.Model != "new-model" || cfg.APIKey != secret {
		t.Fatalf("saved config = %+v", cfg)
	}
}

func TestPostConfigReplacesKeyWhenProvided(t *testing.T) {
	h := testHandler(t, config.Default())
	if err := config.Save(config.Config{BaseURL: "https://old.example/v1", Model: "m", APIKey: "sk-old"}); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodPost, "/api/config",
		`{"base_url":"https://new.example/v1","model":"","api_key":"sk-new"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "sk-new" || cfg.Model != "m" {
		t.Fatalf("saved config = %+v", cfg)
	}
}

func TestPostConfigRejectsInvalidBaseURL(t *testing.T) {
	h := testHandler(t, config.Default())
	initial := config.Config{BaseURL: "https://old.example/v1", Model: "m", APIKey: "sk"}
	if err := config.Save(initial); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodPost, "/api/config",
		`{"base_url":"ftp://bad","model":"m2","api_key":"x"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg != initial {
		t.Fatalf("config changed = %+v", cfg)
	}
}

func TestConfigTestEndpointReportsSuccessAndFailure(t *testing.T) {
	h := testHandler(t, config.Default())

	observed := make(chan struct {
		tokens  int
		content string
	}, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var req struct {
			Messages  []chatMessageForTest `json:"messages"`
			MaxTokens int                  `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		content := ""
		if len(req.Messages) > 1 {
			content = req.Messages[1].Content
		}
		observed <- struct {
			tokens  int
			content string
		}{req.MaxTokens, content}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"pong"}}]}`)
	}))
	defer fake.Close()

	if err := config.Save(config.Config{BaseURL: fake.URL, Model: "fake-model", APIKey: "sk"}); err != nil {
		t.Fatal(err)
	}
	w := call(t, h, http.MethodPost, "/api/config/test", "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var okOut struct {
		OK        bool   `json:"ok"`
		LatencyMS int64  `json:"latency_ms"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &okOut); err != nil {
		t.Fatal(err)
	}
	if !okOut.OK || okOut.Error != "" || okOut.LatencyMS < 0 {
		t.Fatalf("success response = %+v", okOut)
	}
	got := <-observed
	if got.tokens != 8 || got.content != "ping" {
		t.Fatalf("request tokens = %d, content = %q", got.tokens, got.content)
	}

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "upstream down")
	}))
	defer failing.Close()
	if err := config.Save(config.Config{BaseURL: failing.URL, Model: "fake-model", APIKey: "sk"}); err != nil {
		t.Fatal(err)
	}

	w = call(t, h, http.MethodPost, "/api/config/test", "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var badOut struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &badOut); err != nil {
		t.Fatal(err)
	}
	if badOut.OK || badOut.Error == "" || !strings.Contains(badOut.Error, "500") {
		t.Fatalf("failure response = %+v", badOut)
	}
}

func testUpstream(t *testing.T, status int, body string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestConfigTestUsesBodyOverSavedConfig(t *testing.T) {
	h := testHandler(t, config.Default())
	var savedHits, bodyHits atomic.Int32
	saved := testUpstream(t, http.StatusInternalServerError, "wrong upstream", &savedHits)
	if err := config.Save(config.Config{BaseURL: saved.URL, Model: "saved-model", APIKey: "saved-key"}); err != nil {
		t.Fatal(err)
	}

	var gotAuth, gotModel string
	observed := make(chan struct{}, 1)
	body := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyHits.Add(1)
		gotAuth = r.Header.Get("Authorization")
		var req struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		gotModel = req.Model
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"pong"}}]}`)
		observed <- struct{}{}
	}))
	defer body.Close()

	payload := fmt.Sprintf(`{"base_url":%q,"model":"body-model","api_key":"body-key"}`, body.URL)
	w := call(t, h, http.MethodPost, "/api/config/test", payload)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Error != "" {
		t.Fatalf("response = %+v", out)
	}
	<-observed
	if savedHits.Load() != 0 || bodyHits.Load() != 1 {
		t.Fatalf("saved hits = %d, body hits = %d", savedHits.Load(), bodyHits.Load())
	}
	if gotAuth != "Bearer body-key" || gotModel != "body-model" {
		t.Fatalf("auth = %q, model = %q", gotAuth, gotModel)
	}
}

func TestConfigTestFallsBackToSavedConfig(t *testing.T) {
	h := testHandler(t, config.Default())
	var savedHits atomic.Int32
	saved := testUpstream(t, http.StatusOK, `{"choices":[{"message":{"content":"pong"}}]}`, &savedHits)
	if err := config.Save(config.Config{BaseURL: saved.URL, Model: "saved-model", APIKey: "saved-key"}); err != nil {
		t.Fatal(err)
	}

	for _, payload := range []string{"", "{}"} {
		savedHits.Store(0)
		w := call(t, h, http.MethodPost, "/api/config/test", payload)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Fatalf("payload %q: status = %d, body = %s", payload, w.Code, w.Body.String())
		}
		if savedHits.Load() != 1 {
			t.Fatalf("payload %q: saved hits = %d, want 1", payload, savedHits.Load())
		}
	}
}

func TestConfigTestRejectsInvalidInput(t *testing.T) {
	h := testHandler(t, config.Default())
	var hits atomic.Int32
	up := testUpstream(t, http.StatusOK, `{"choices":[{"message":{"content":"pong"}}]}`, &hits)
	if err := config.Save(config.Config{BaseURL: up.URL, Model: "m", APIKey: "sk"}); err != nil {
		t.Fatal(err)
	}

	check := func(payload, want string) {
		t.Helper()
		w := call(t, h, http.MethodPost, "/api/config/test", payload)
		if w.Code != http.StatusOK {
			t.Fatalf("payload %q: status = %d", payload, w.Code)
		}
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("payload %q: body = %s, want %q", payload, w.Body.String(), want)
		}
	}
	check(`{"base_url":"ftp://bad","api_key":"sk"}`, "base_url")

	if err := config.Save(config.Config{BaseURL: up.URL, Model: "m"}); err != nil {
		t.Fatal(err)
	}
	check(`{"base_url":"`+up.URL+`","api_key":""}`, "未配置 API Key")
	check("", "未配置 API Key")
	if hits.Load() != 0 {
		t.Fatalf("upstream hit %d times on invalid input", hits.Load())
	}
}

type chatMessageForTest struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func TestJobUsesConfigSavedAfterHandlerStart(t *testing.T) {
	h := testHandler(t, config.Config{BaseURL: "http://127.0.0.1:1/v1", Model: "stale"})

	const content = "【世界观】一段\n【主角】一段\n【金手指】一段\n【开篇冲突】一段"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, content)
	}))
	t.Cleanup(fake.Close)

	id := createBook(t, h, "热更新书", "都市")
	if err := config.Save(config.Config{BaseURL: fake.URL, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}

	j := waitJob(t, h, submitJob(t, h, fmt.Sprintf("/api/books/%d/setting", id), "{}"))
	fake.Close()
	if j.State != "done" {
		t.Fatalf("job = %+v", j)
	}
	if d := getDetail(t, h, id); d.Setting != content {
		t.Fatalf("setting = %q, want %q", d.Setting, content)
	}
}

func TestConfigModelsListsSortedUnique(t *testing.T) {
	h := testHandler(t, config.Default())
	for _, tc := range []struct {
		name string
		body string
	}{
		{"wrapped", `{"data":[{"id":"z-model","owned_by":"org-z"},{"id":"a-model","owned_by":"org-a"},{"id":"b-model"},{"id":"a-model","owned_by":"ignored"}]}`},
		{"array", `[{"id":"z-model"},{"id":"a-model","owned_by":"org-a"},{"id":"b-model"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.URL.Path != "/models" {
					t.Errorf("path = %q", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.body)
			}))
			defer fake.Close()

			payload := fmt.Sprintf(`{"base_url":%q,"api_key":"sk"}`, fake.URL)
			w := call(t, h, http.MethodPost, "/api/config/models", payload)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
			var out struct {
				OK     bool        `json:"ok"`
				Models []modelInfo `json:"models"`
				Error  string      `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if !out.OK || out.Error != "" {
				t.Fatalf("response = %+v", out)
			}
			ids := make([]string, 0, len(out.Models))
			for _, m := range out.Models {
				ids = append(ids, m.ID)
			}
			if got := strings.Join(ids, ","); got != "a-model,b-model,z-model" {
				t.Fatalf("models = %+v, ids = %q", out.Models, got)
			}
			if out.Models[0].OwnedBy != "org-a" {
				t.Fatalf("owned_by = %q", out.Models[0].OwnedBy)
			}
			if hits.Load() != 1 {
				t.Fatalf("upstream hits = %d", hits.Load())
			}
		})
	}
}

func TestConfigModelsReportsUpstreamFailure(t *testing.T) {
	h := testHandler(t, config.Default())
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "upstream exploded")
	}))
	defer fake.Close()

	payload := fmt.Sprintf(`{"base_url":%q,"api_key":"sk"}`, fake.URL)
	w := call(t, h, http.MethodPost, "/api/config/models", payload)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.OK || !strings.Contains(out.Error, "500") || !strings.Contains(out.Error, "upstream exploded") {
		t.Fatalf("response = %+v", out)
	}
}

func TestConfigModelsRejectsInvalidBaseURL(t *testing.T) {
	h := testHandler(t, config.Default())
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer fake.Close()
	if err := config.Save(config.Config{BaseURL: fake.URL, Model: "m", APIKey: "sk"}); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodPost, "/api/config/models", `{"base_url":"ftp://bad","api_key":"sk"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if hits.Load() != 0 {
		t.Fatalf("upstream hit %d times on invalid input", hits.Load())
	}
}

func TestConfigModelsFallsBackToSavedAPIKey(t *testing.T) {
	h := testHandler(t, config.Default())
	const secret = "sk-saved-models"
	gotAuth := make(chan string, 1)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
	}))
	defer fake.Close()
	if err := config.Save(config.Config{BaseURL: fake.URL, Model: "m", APIKey: secret}); err != nil {
		t.Fatal(err)
	}

	w := call(t, h, http.MethodPost, "/api/config/models", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if auth := <-gotAuth; auth != "Bearer "+secret {
		t.Fatalf("authorization = %q, want %q", auth, "Bearer "+secret)
	}
}
