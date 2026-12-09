// Package config handles loading, saving, and resolving onepixel CLI configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultAPIURL is the production onepixel API base URL used when no override is configured.
	DefaultAPIURL = "https://onepixel.link"

	envConfigPath = "ONEPIXEL_CONFIG"
	envAPIURL     = "ONEPIXEL_API_URL"
	envToken      = "ONEPIXEL_TOKEN"
	envAPIKey     = "ONEPIXEL_API_KEY"
)

// Config represents persisted CLI configuration stored on disk.
type Config struct {
	APIURL string `json:"api_url,omitempty"`
	Token  string `json:"token,omitempty"`
	Email  string `json:"email,omitempty"`
	UserID uint64 `json:"user_id,omitempty"`
}

// Resolved holds effective runtime configuration after applying flag, env, stored, and default precedence.
type Resolved struct {
	ConfigPath string
	APIURL     string
	Token      string
	APIKey     string
	Email      string
	UserID     uint64
	Stored     *Config
}

// ClearAuth clears authentication fields while preserving APIURL.
func (c *Config) ClearAuth() {
	if c == nil {
		return
	}
	c.Token = ""
	c.Email = ""
	c.UserID = 0
}

// DefaultPath returns the configuration file path, honoring ONEPIXEL_CONFIG if set.
func DefaultPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv(envConfigPath)); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "onepixel", "config.json"), nil
}

// Load reads and parses the config file at path (or DefaultPath if empty).
// A missing file is not an error and returns an empty Config.
func Load(path string) (*Config, error) {
	resolvedPath, err := resolvePath(path)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(resolvedPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("read config %q: %w", resolvedPath, err)
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return &Config{}, nil
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", resolvedPath, err)
	}
	return &cfg, nil
}

// Save writes cfg atomically with 0600 permissions to path (or DefaultPath if empty).
func Save(path string, cfg *Config) error {
	resolvedPath, err := resolvePath(path)
	if err != nil {
		return err
	}
	if cfg == nil {
		cfg = &Config{}
	}

	dir := filepath.Dir(resolvedPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory %q: %w", dir, err)
	}

	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpName, resolvedPath); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace config file %q: %w", resolvedPath, err)
	}
	return nil
}

// Resolve loads the stored config and resolves runtime values with precedence:
//   - APIURL: flagAPIURL > ONEPIXEL_API_URL > stored.APIURL > DefaultAPIURL (trimmed trailing "/")
//   - Token: flagToken > ONEPIXEL_TOKEN > stored.Token
//   - APIKey: flagAPIKey > ONEPIXEL_API_KEY
//
// Email and UserID are populated from the stored config only when the effective token
// was not overridden to a different value by flags or environment variables.
func Resolve(path, flagAPIURL, flagToken, flagAPIKey string) (*Resolved, error) {
	resolvedPath, err := resolvePath(path)
	if err != nil {
		return nil, err
	}

	stored, err := Load(resolvedPath)
	if err != nil {
		return nil, err
	}

	apiURL := firstNonEmpty(flagAPIURL, os.Getenv(envAPIURL), stored.APIURL, DefaultAPIURL)
	apiURL = strings.TrimRight(apiURL, "/")
	if apiURL == "" {
		apiURL = DefaultAPIURL
	}

	tokenOverride := firstNonEmpty(flagToken, os.Getenv(envToken))
	token := firstNonEmpty(tokenOverride, stored.Token)
	apiKey := firstNonEmpty(flagAPIKey, os.Getenv(envAPIKey))

	var email string
	var userID uint64
	if tokenOverride == "" || token == strings.TrimSpace(stored.Token) {
		email = stored.Email
		userID = stored.UserID
	}

	return &Resolved{
		ConfigPath: resolvedPath,
		APIURL:     apiURL,
		Token:      token,
		APIKey:     apiKey,
		Email:      email,
		UserID:     userID,
		Stored:     stored,
	}, nil
}

func resolvePath(path string) (string, error) {
	if p := strings.TrimSpace(path); p != "" {
		return p, nil
	}
	return DefaultPath()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
