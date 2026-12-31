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
	require.NoError(t, os.WriteFile(valid, []byte("detector_timeout: 15s\nstream_name: TEST_PHOTOS\n"), 0o600))
	invalid := filepath.Join(tmp, "invalid.yaml")
	require.NoError(t, os.WriteFile(invalid, []byte("detector_timeout: 0s\n"), 0o600))

	cfg, err := Load(valid)
	require.NoError(t, err)
	assert.Equal(t, 15*time.Second, cfg.DetectorTimeout)
	assert.Equal(t, "TEST_PHOTOS", cfg.StreamName)

	cfgDefault, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, "face-scan-service", cfgDefault.ServiceName)

	_, err = Load(filepath.Join(tmp, "missing.yaml"))
	require.Error(t, err)

	_, err = Load(invalid)
	require.Error(t, err)
}
