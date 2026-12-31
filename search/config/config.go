package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config holds strongly typed configuration for the search microservice.
type Config struct {
	ServiceName   string `mapstructure:"service_name"`
	ServerAddress string `mapstructure:"server_address"`
	AppEnv        string `mapstructure:"app_env"`
	LogLevel      string `mapstructure:"log_level"`
	MongoURI      string `mapstructure:"-"`
	MongoDB       string `mapstructure:"mongo_db"`
	NATSURL       string `mapstructure:"nats_url"`
	StreamName    string `mapstructure:"stream_name"`
}

// Load reads config from file and env variables (MONGO_URI strictly from env).
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetDefault("service_name", "search-service")
	v.SetDefault("server_address", ":8084")
	v.SetDefault("app_env", "development")
	v.SetDefault("log_level", "info")
	v.SetDefault("mongo_db", "search_db")
	v.SetDefault("nats_url", "nats://localhost:4222")
	v.SetDefault("stream_name", "PHOTOS")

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
	cfg.MongoURI = os.Getenv("MONGO_URI")
	return &cfg, nil
}
