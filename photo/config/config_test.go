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
	badTopK := filepath.Join(tmp, "bad_topk.yaml")
	require.NoError(t, os.WriteFile(badTopK, []byte("suggestion_top_k: 0\n"), 0o600))
	badQdrantPort := filepath.Join(tmp, "bad_qdrant_port.yaml")
	require.NoError(t, os.WriteFile(badQdrantPort, []byte("qdrant_port: 0\n"), 0o600))
	badQdrantColl := filepath.Join(tmp, "bad_qdrant_coll.yaml")
	require.NoError(t, os.WriteFile(badQdrantColl, []byte("qdrant_collection: \"\"\n"), 0o600))

	t.Setenv("MONGO_URI", "mongodb://photo")
	t.Setenv("QDRANT_API_KEY", "test-key")
	cfg, err := Load(valid)
	require.NoError(t, err)
	assert.Equal(t, int64(1024), cfg.MaxFileSizeBytes)
	assert.Equal(t, 300, cfg.ThumbnailMaxEdge)
	assert.InDelta(t, 0.38, cfg.SuggestionThreshold, 1e-6)
	assert.Equal(t, 5, cfg.SuggestionTopK)
	assert.Equal(t, 6334, cfg.QdrantPort)
	assert.Equal(t, "face_embeddings", cfg.QdrantCollection)
	assert.Equal(t, "test-key", cfg.QdrantAPIKey)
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
	_, err = Load(badTopK)
	require.Error(t, err)
	_, err = Load(badQdrantPort)
	require.Error(t, err)
	_, err = Load(badQdrantColl)
	require.Error(t, err)
}
