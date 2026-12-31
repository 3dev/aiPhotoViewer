package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds strongly typed configuration for the auth microservice.
type Config struct {
	ServiceName     string        `mapstructure:"service_name"`
	ServerAddress   string        `mapstructure:"server_address"`
	AppEnv          string        `mapstructure:"app_env"`
	LogLevel        string        `mapstructure:"log_level"`
	MongoURI        string        `mapstructure:"-"`
	MongoDB         string        `mapstructure:"mongo_db"`
	JWTSecret       string        `mapstructure:"-"`
	AccessTokenTTL  time.Duration `mapstructure:"access_token_ttl"`
	RefreshTokenTTL time.Duration `mapstructure:"refresh_token_ttl"`
	CookieSecure    bool          `mapstructure:"cookie_secure"`
	BcryptCost      int           `mapstructure:"bcrypt_cost"`
}

// Load reads non-secret defaults from config/config.yaml and overrides from environment variables.
// Sensitive settings (MONGO_URI, JWT_SECRET) are loaded exclusively from environment variables.
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetDefault("service_name", "auth-service")
	v.SetDefault("server_address", ":8081")
	v.SetDefault("app_env", "development")
	v.SetDefault("log_level", "info")
	v.SetDefault("mongo_db", "auth_db")
	v.SetDefault("access_token_ttl", "15m")
	v.SetDefault("refresh_token_ttl", "168h")
	v.SetDefault("cookie_secure", false)
	v.SetDefault("bcrypt_cost", 12)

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

	// Secrets strictly from environment variables.
	cfg.MongoURI = os.Getenv("MONGO_URI")
	cfg.JWTSecret = os.Getenv("JWT_SECRET")

	if cfg.AccessTokenTTL <= 0 {
		return nil, fmt.Errorf("access_token_ttl must be positive")
	}
	if cfg.RefreshTokenTTL <= 0 {
		return nil, fmt.Errorf("refresh_token_ttl must be positive")
	}
	if cfg.BcryptCost < 4 || cfg.BcryptCost > 31 {
		return nil, fmt.Errorf("bcrypt_cost must be between 4 and 31")
	}
	return &cfg, nil
}
