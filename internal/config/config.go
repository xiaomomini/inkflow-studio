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
		BaseURL: "http://127.0.0.1:8901/v1",
		Model:   "deepseek-v4.1-flash",
	}
}

// Path returns the config file location.
func Path() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".inkflow", "config.json")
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
