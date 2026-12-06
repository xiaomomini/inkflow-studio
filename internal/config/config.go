package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config holds the OpenAI-compatible endpoint settings.
type Config struct {
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

// Default returns the built-in configuration used when a field is missing.
func Default() Config {
	return Config{
		BaseURL: "https://opencode.ai/zen/go/v1",
		APIKey:  "",
		Model:   "deepseek-v4.1-flash",
	}
}

// Path returns the config file location. INKFLOW_CONFIG overrides the default,
// which keeps tests and portable installs away from the real user profile
// (Windows does not honour HOME, so a HOME-only override is not enough).
func Path() string {
	if p := os.Getenv("INKFLOW_CONFIG"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".inkflow", "config.json")
}

// Exists reports whether a saved config file is present.
func Exists() bool {
	_, err := os.Stat(Path())
	return err == nil
}

// Save writes cfg to ~/.inkflow/config.json, creating the directory with
// mode 0700 and the file with mode 0600.
func Save(cfg Config) error {
	dir := filepath.Dir(Path())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, Path()); err != nil {
		return err
	}
	return os.Chmod(dir, 0700)
}

// Load reads ~/.inkflow/config.json and applies environment overrides.
// A missing file is not an error; malformed JSON is.
func Load() (Config, error) {
	cfg := Default()

	b, err := os.ReadFile(Path())
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, err
		}
	case errors.Is(err, os.ErrNotExist):
		// use defaults
	default:
		return cfg, err
	}

	if v, ok := os.LookupEnv("INKFLOW_BASE_URL"); ok {
		cfg.BaseURL = v
	}
	if v, ok := os.LookupEnv("INKFLOW_API_KEY"); ok {
		cfg.APIKey = v
	}
	if v, ok := os.LookupEnv("INKFLOW_MODEL"); ok {
		cfg.Model = v
	}

	return cfg, nil
}
