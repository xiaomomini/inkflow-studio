package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func clearInkflowEnvForConfigTest(t *testing.T) {
	t.Helper()
	for _, key := range []string{"INKFLOW_BASE_URL", "INKFLOW_API_KEY", "INKFLOW_MODEL"} {
		old, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if ok {
				os.Setenv(key, old)
			} else {
				os.Unsetenv(key)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	clearInkflowEnvForConfigTest(t)
	want := Config{BaseURL: "https://opencode.ai/zen/go/v1", Model: "deepseek-v4.1-flash"}
	if got := Default(); got != want {
		t.Fatalf("default = %+v, want %+v", got, want)
	}
}

func TestSaveLoadRoundTripAndPermissions(t *testing.T) {
	t.Setenv("INKFLOW_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	clearInkflowEnvForConfigTest(t)

	want := Config{BaseURL: "https://example.test/v1", APIKey: "sk-secret-123", Model: "test-model"}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("loaded = %+v, want %+v", got, want)
	}

	if runtime.GOOS == "windows" {
		// Windows has no POSIX mode bits; access is controlled by ACLs.
		return
	}
	st, err := os.Stat(Path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := st.Mode().Perm(); perm != 0600 {
		t.Fatalf("config mode = %o, want 600", perm)
	}
	dirSt, err := os.Stat(filepath.Dir(Path()))
	if err != nil {
		t.Fatal(err)
	}
	if perm := dirSt.Mode().Perm(); perm != 0700 {
		t.Fatalf("dir mode = %o, want 700", perm)
	}
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	t.Setenv("INKFLOW_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	clearInkflowEnvForConfigTest(t)

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := Default(); got != want {
		t.Fatalf("loaded = %+v, want %+v", got, want)
	}
}
