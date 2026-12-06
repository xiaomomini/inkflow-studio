package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/config"
)

func TestChatParsesContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q, want /chat/completions", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"【世界观】测试内容"}}]}`))
	}))
	defer srv.Close()

	cfg := config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"}
	got, err := Chat(context.Background(), cfg, "system", "user", 100)
	if err != nil {
		t.Fatal(err)
	}
	if got != "【世界观】测试内容" {
		t.Fatalf("content = %q", got)
	}
}

func TestChatSetsSessionHeader(t *testing.T) {
	sessionRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid := r.Header.Get("x-opencode-session")
		if !sessionRe.MatchString(sid) {
			t.Errorf("x-opencode-session = %q, want UUID", sid)
		}
		seen = append(seen, sid)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	cfg := config.Config{BaseURL: srv.URL, Model: "test-model"}
	for i := 0; i < 2; i++ {
		if _, err := Chat(context.Background(), cfg, "system", "user", 10); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 || seen[0] == seen[1] {
		t.Fatalf("session ids = %v, want two distinct ids", seen)
	}
}

func TestChatReturnsStatusOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("upstream exploded"))
	}))
	defer srv.Close()

	cfg := config.Config{BaseURL: srv.URL, APIKey: "", Model: "test-model"}
	_, err := Chat(context.Background(), cfg, "system", "user", 100)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("error = %v, want status code 500", err)
	}
	if !strings.Contains(err.Error(), "upstream exploded") {
		t.Fatalf("error = %v, want response body", err)
	}
}
