package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	tmp := t.TempDir()
	valid := filepath.Join(tmp, "config.yaml")
	require.NoError(t, os.WriteFile(valid, []byte("request_timeout: 10s\nupload_timeout: 60s\n"), 0o600))
	bad := filepath.Join(tmp, "bad.yaml")
	require.NoError(t, os.WriteFile(bad, []byte("request_timeout: 0s\n"), 0o600))
	t.Setenv("JWT_SECRET", "super-secret-value")

	cfg, err := Load(valid)
	require.NoError(t, err)
	assert.Equal(t, 10*time.Second, cfg.RequestTimeout)
	assert.Equal(t, "super-secret-value", cfg.JWTSecret)

	def, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, "api-gateway", def.ServiceName)

	_, err = Load(filepath.Join(tmp, "missing.yaml"))
	require.Error(t, err)
	_, err = Load(bad)
	require.Error(t, err)
}
