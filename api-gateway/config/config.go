package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds strongly typed configuration for api-gateway.
type Config struct {
	ServiceName      string        `mapstructure:"service_name"`
	ServerAddress    string        `mapstructure:"server_address"`
	AppEnv           string        `mapstructure:"app_env"`
	LogLevel         string        `mapstructure:"log_level"`
	AuthServiceURL   string        `mapstructure:"auth_service_url"`
	PhotoServiceURL  string        `mapstructure:"photo_service_url"`
	SearchServiceURL string        `mapstructure:"search_service_url"`
	RequestTimeout   time.Duration `mapstructure:"request_timeout"`
	UploadTimeout    time.Duration `mapstructure:"upload_timeout"`
	JWTSecret        string        `mapstructure:"-"`
}

// Load reads config from file and environment variables (JWT_SECRET strictly from env).
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetDefault("service_name", "api-gateway")
	v.SetDefault("server_address", ":8080")
	v.SetDefault("app_env", "development")
	v.SetDefault("log_level", "info")
	v.SetDefault("auth_service_url", "http://localhost:8081")
	v.SetDefault("photo_service_url", "http://localhost:8082")
	v.SetDefault("search_service_url", "http://localhost:8084")
	v.SetDefault("request_timeout", "30s")
	v.SetDefault("upload_timeout", "120s")

	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config file failed: %w", err)
		}
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("./config")
		v.AddConfigPath(".")
		if err := v.ReadInConfig(); err != nil {
			if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
				return nil, fmt.Errorf("read config failed: %w", err)
			}
		}
	}

	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config failed: %w", err)
	}
	cfg.JWTSecret = os.Getenv("JWT_SECRET")
	if cfg.RequestTimeout <= 0 || cfg.UploadTimeout <= 0 {
		return nil, fmt.Errorf("timeouts must be positive")
	}
	return &cfg, nil
}
