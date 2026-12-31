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
	require.NoError(t, os.WriteFile(valid, []byte("mongo_db: search_test\n"), 0o600))
	t.Setenv("MONGO_URI", "mongodb://search")

	cfg, err := Load(valid)
	require.NoError(t, err)
	assert.Equal(t, "search_test", cfg.MongoDB)
	assert.Equal(t, "mongodb://search", cfg.MongoURI)

	def, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, "search-service", def.ServiceName)

	_, err = Load(filepath.Join(tmp, "missing.yaml"))
	require.Error(t, err)
}
