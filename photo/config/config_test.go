package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	tmp := t.TempDir()
	valid := filepath.Join(tmp, "config.yaml")
	require.NoError(t, os.WriteFile(valid, []byte("max_file_size_bytes: 1024\nthumbnail_max_edge: 300\n"), 0o600))
	badSize := filepath.Join(tmp, "bad_size.yaml")
	require.NoError(t, os.WriteFile(badSize, []byte("max_file_size_bytes: 0\n"), 0o600))
	badThumb := filepath.Join(tmp, "bad_thumb.yaml")
	require.NoError(t, os.WriteFile(badThumb, []byte("thumbnail_max_edge: 0\n"), 0o600))
	badThresh := filepath.Join(tmp, "bad_thresh.yaml")
	require.NoError(t, os.WriteFile(badThresh, []byte("suggestion_threshold: 1.5\n"), 0o600))

	t.Setenv("MONGO_URI", "mongodb://photo")
	cfg, err := Load(valid)
	require.NoError(t, err)
	assert.Equal(t, int64(1024), cfg.MaxFileSizeBytes)
	assert.Equal(t, 300, cfg.ThumbnailMaxEdge)
	assert.InDelta(t, 0.38, cfg.SuggestionThreshold, 1e-6)
	assert.Equal(t, "mongodb://photo", cfg.MongoURI)

	def, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, "photo-service", def.ServiceName)

	_, err = Load(filepath.Join(tmp, "missing.yaml"))
	require.Error(t, err)
	_, err = Load(badSize)
	require.Error(t, err)
	_, err = Load(badThumb)
	require.Error(t, err)
	_, err = Load(badThresh)
	require.Error(t, err)
}
