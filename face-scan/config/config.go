package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds strongly typed configuration for the face-scan worker.
type Config struct {
	ServiceName     string        `mapstructure:"service_name"`
	ServerAddress   string        `mapstructure:"server_address"`
	AppEnv          string        `mapstructure:"app_env"`
	LogLevel        string        `mapstructure:"log_level"`
	NATSURL         string        `mapstructure:"nats_url"`
	StorageRoot     string        `mapstructure:"storage_root"`
	DetectorURL     string        `mapstructure:"detector_url"`
	DetectorTimeout time.Duration `mapstructure:"detector_timeout"`
	StreamName      string        `mapstructure:"stream_name"`
	ConsumerName    string        `mapstructure:"consumer_name"`
}

// Load reads config from file and environment variables.
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetDefault("service_name", "face-scan-service")
	v.SetDefault("server_address", ":8083")
	v.SetDefault("app_env", "development")
	v.SetDefault("log_level", "info")
	v.SetDefault("nats_url", "nats://localhost:4222")
	v.SetDefault("storage_root", "/data/photos")
	v.SetDefault("detector_url", "http://localhost:8085")
	v.SetDefault("detector_timeout", "30s")
	v.SetDefault("stream_name", "PHOTOS")
	v.SetDefault("consumer_name", "face-scan-uploaded")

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
	if cfg.DetectorTimeout <= 0 {
		return nil, fmt.Errorf("detector_timeout must be positive")
	}
	return &cfg, nil
}
