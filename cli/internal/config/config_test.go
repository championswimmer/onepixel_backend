package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultPath_RespectsEnv(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom", "config.json")
	t.Setenv(envConfigPath, custom)

	got, err := DefaultPath()
	require.NoError(t, err)
	assert.Equal(t, custom, got)
}

func TestDefaultPath_FallbackToUserConfigDir(t *testing.T) {
	t.Setenv(envConfigPath, "")

	got, err := DefaultPath()
	require.NoError(t, err)

	base, err := os.UserConfigDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(base, "onepixel", "config.json"), got)
}

func TestLoad_MissingFileReturnsEmptyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist", "config.json")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, &Config{}, cfg)
}

func TestLoad_InvalidJSONReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte("{not-json"), 0o600))

	_, err := Load(path)
	require.Error(t, err)
}

func TestSaveAndLoad_RoundtripAndPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "onepixel")
	path := filepath.Join(dir, "config.json")

	want := &Config{
		APIURL: "https://api.example.com",
		Token:  "jwt-secret-token",
		Email:  "alice@example.com",
		UserID: 42,
	}

	require.NoError(t, Save(path, want))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	if runtime.GOOS != "windows" {
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())

		dirInfo, err := os.Stat(dir)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	}

	// Verify atomic overwrite updates existing file and keeps 0600 permissions.
	wantUpdated := &Config{
		APIURL: "https://api2.example.com",
		Token:  "new-token",
		Email:  "bob@example.com",
		UserID: 99,
	}
	require.NoError(t, Save(path, wantUpdated))

	gotUpdated, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, wantUpdated, gotUpdated)
	if runtime.GOOS != "windows" {
		fileInfo, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())
	}
}

func TestSaveAndLoad_UsesEnvDefaultPathWhenEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "env-cfg", "config.json")
	t.Setenv(envConfigPath, path)

	want := &Config{
		APIURL: "http://localhost:3000",
		Token:  "tok-123",
		Email:  "user@test.com",
		UserID: 7,
	}
	require.NoError(t, Save("", want))

	got, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolve_PrecedenceAndTrailingSlashTrimming(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	stored := &Config{
		APIURL: "https://stored.example.com///",
		Token:  "stored-token",
		Email:  "stored@example.com",
		UserID: 12,
	}
	require.NoError(t, Save(path, stored))

	t.Run("defaults when nothing stored or overridden", func(t *testing.T) {
		t.Setenv(envAPIURL, "")
		t.Setenv(envToken, "")
		t.Setenv(envAPIKey, "")
		missing := filepath.Join(t.TempDir(), "missing.json")

		res, err := Resolve(missing, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, missing, res.ConfigPath)
		assert.Equal(t, DefaultAPIURL, res.APIURL)
		assert.Empty(t, res.Token)
		assert.Empty(t, res.APIKey)
		assert.Empty(t, res.Email)
		assert.Zero(t, res.UserID)
		assert.Equal(t, &Config{}, res.Stored)
	})

	t.Run("stored config used when no env or flags", func(t *testing.T) {
		t.Setenv(envAPIURL, "")
		t.Setenv(envToken, "")
		t.Setenv(envAPIKey, "")

		res, err := Resolve(path, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "https://stored.example.com", res.APIURL)
		assert.Equal(t, "stored-token", res.Token)
		assert.Empty(t, res.APIKey)
		assert.Equal(t, "stored@example.com", res.Email)
		assert.Equal(t, uint64(12), res.UserID)
	})

	t.Run("env overrides stored config", func(t *testing.T) {
		t.Setenv(envAPIURL, "https://env.example.com/")
		t.Setenv(envToken, "env-token")
		t.Setenv(envAPIKey, "env-api-key")

		res, err := Resolve(path, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "https://env.example.com", res.APIURL)
		assert.Equal(t, "env-token", res.Token)
		assert.Equal(t, "env-api-key", res.APIKey)
		// Email/UserID are omitted when token is overridden to a different token.
		assert.Empty(t, res.Email)
		assert.Zero(t, res.UserID)
		assert.Equal(t, stored, res.Stored)
	})

	t.Run("flags override env and stored config", func(t *testing.T) {
		t.Setenv(envAPIURL, "https://env.example.com")
		t.Setenv(envToken, "env-token")
		t.Setenv(envAPIKey, "env-api-key")

		res, err := Resolve(path, "https://flag.example.com//", "flag-token", "flag-api-key")
		require.NoError(t, err)
		assert.Equal(t, "https://flag.example.com", res.APIURL)
		assert.Equal(t, "flag-token", res.Token)
		assert.Equal(t, "flag-api-key", res.APIKey)
		assert.Empty(t, res.Email)
		assert.Zero(t, res.UserID)
	})

	t.Run("token override matching stored token preserves email and user id", func(t *testing.T) {
		t.Setenv(envAPIURL, "")
		t.Setenv(envToken, "stored-token")
		t.Setenv(envAPIKey, "")

		res, err := Resolve(path, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "stored-token", res.Token)
		assert.Equal(t, "stored@example.com", res.Email)
		assert.Equal(t, uint64(12), res.UserID)
	})
}

func TestConfig_ClearAuth(t *testing.T) {
	cfg := &Config{
		APIURL: "https://custom.onepixel.link",
		Token:  "jwt-token",
		Email:  "user@example.com",
		UserID: 55,
	}

	cfg.ClearAuth()
	assert.Equal(t, "https://custom.onepixel.link", cfg.APIURL)
	assert.Empty(t, cfg.Token)
	assert.Empty(t, cfg.Email)
	assert.Zero(t, cfg.UserID)

	var nilCfg *Config
	nilCfg.ClearAuth()
}
