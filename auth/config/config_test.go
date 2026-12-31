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
	tmpDir := t.TempDir()
	validFile := filepath.Join(tmpDir, "config.yaml")
	err := os.WriteFile(validFile, []byte(`
service_name: auth-test
server_address: ":9081"
app_env: test
log_level: debug
mongo_db: auth_test_db
access_token_ttl: 10m
refresh_token_ttl: 24h
cookie_secure: true
bcrypt_cost: 4
`), 0o600)
	require.NoError(t, err)

	badTTLFile := filepath.Join(tmpDir, "bad_ttl.yaml")
	err = os.WriteFile(badTTLFile, []byte("access_token_ttl: 0s\n"), 0o600)
	require.NoError(t, err)

	badRefreshFile := filepath.Join(tmpDir, "bad_refresh.yaml")
	err = os.WriteFile(badRefreshFile, []byte("refresh_token_ttl: 0s\n"), 0o600)
	require.NoError(t, err)

	badCostFile := filepath.Join(tmpDir, "bad_cost.yaml")
	err = os.WriteFile(badCostFile, []byte("bcrypt_cost: 2\n"), 0o600)
	require.NoError(t, err)

	tests := []struct {
		name    string
		path    string
		envs    map[string]string
		wantErr bool
		check   func(t *testing.T, cfg *Config)
	}{
		{
			name: "loads valid file and env secrets",
			path: validFile,
			envs: map[string]string{
				"MONGO_URI":  "mongodb://u:p@localhost:27017/auth_db",
				"JWT_SECRET": "secret-value",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "auth-test", cfg.ServiceName)
				assert.Equal(t, ":9081", cfg.ServerAddress)
				assert.Equal(t, "debug", cfg.LogLevel)
				assert.Equal(t, 10*time.Minute, cfg.AccessTokenTTL)
				assert.Equal(t, 24*time.Hour, cfg.RefreshTokenTTL)
				assert.True(t, cfg.CookieSecure)
				assert.Equal(t, 4, cfg.BcryptCost)
				assert.Equal(t, "mongodb://u:p@localhost:27017/auth_db", cfg.MongoURI)
				assert.Equal(t, "secret-value", cfg.JWTSecret)
			},
		},
		{
			name: "loads defaults when no path specified",
			path: "",
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "auth-service", cfg.ServiceName)
				assert.Equal(t, 15*time.Minute, cfg.AccessTokenTTL)
			},
		},
		{
			name:    "fails on missing explicit file",
			path:    filepath.Join(tmpDir, "missing.yaml"),
			wantErr: true,
		},
		{
			name:    "fails on invalid access ttl",
			path:    badTTLFile,
			wantErr: true,
		},
		{
			name:    "fails on invalid refresh ttl",
			path:    badRefreshFile,
			wantErr: true,
		},
		{
			name:    "fails on invalid bcrypt cost",
			path:    badCostFile,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.envs {
				t.Setenv(k, v)
			}
			cfg, err := Load(tc.path)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			tc.check(t, cfg)
		})
	}
}
