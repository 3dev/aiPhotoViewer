package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config holds strongly typed configuration for the photo microservice.
type Config struct {
	ServiceName      string `mapstructure:"service_name"`
	ServerAddress    string `mapstructure:"server_address"`
	AppEnv           string `mapstructure:"app_env"`
	LogLevel         string `mapstructure:"log_level"`
	MongoURI         string `mapstructure:"-"`
	MongoDB          string `mapstructure:"mongo_db"`
	NATSURL          string `mapstructure:"nats_url"`
	StorageRoot      string `mapstructure:"storage_root"`
	MaxFileSizeBytes int64  `mapstructure:"max_file_size_bytes"`
	ThumbnailMaxEdge int    `mapstructure:"thumbnail_max_edge"`
	StreamName          string  `mapstructure:"stream_name"`
	ConsumerName        string  `mapstructure:"consumer_name"`
	SuggestionThreshold float64 `mapstructure:"suggestion_threshold"`
	SuggestionTopK      int     `mapstructure:"suggestion_top_k"`
	QdrantHost          string  `mapstructure:"qdrant_host"`
	QdrantPort          int     `mapstructure:"qdrant_port"`
	QdrantCollection    string  `mapstructure:"qdrant_collection"`
	QdrantAPIKey        string  `mapstructure:"-"`
}

// Load reads config from file and env variables (MONGO_URI strictly from env).
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetDefault("service_name", "photo-service")
	v.SetDefault("server_address", ":8082")
	v.SetDefault("app_env", "development")
	v.SetDefault("log_level", "info")
	v.SetDefault("mongo_db", "photo_db")
	v.SetDefault("nats_url", "nats://localhost:4222")
	v.SetDefault("storage_root", "/data/photos")
	v.SetDefault("max_file_size_bytes", int64(20*1024*1024))
	v.SetDefault("thumbnail_max_edge", 400)
	v.SetDefault("stream_name", "PHOTOS")
	v.SetDefault("consumer_name", "photo-scanned")
	v.SetDefault("suggestion_threshold", 0.38)
	v.SetDefault("suggestion_top_k", 5)
	v.SetDefault("qdrant_host", "")
	v.SetDefault("qdrant_port", 6334)
	v.SetDefault("qdrant_collection", "face_embeddings")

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
	cfg.QdrantAPIKey = os.Getenv("QDRANT_API_KEY")
	if cfg.MaxFileSizeBytes <= 0 {
		return nil, fmt.Errorf("max_file_size_bytes must be positive")
	}
	if cfg.ThumbnailMaxEdge <= 0 {
		return nil, fmt.Errorf("thumbnail_max_edge must be positive")
	}
	if cfg.SuggestionThreshold <= 0 || cfg.SuggestionThreshold > 1.0 {
		return nil, fmt.Errorf("suggestion_threshold must be in (0, 1]")
	}
	if cfg.SuggestionTopK <= 0 {
		return nil, fmt.Errorf("suggestion_top_k must be positive")
	}
	if cfg.QdrantPort <= 0 {
		return nil, fmt.Errorf("qdrant_port must be positive")
	}
	if cfg.QdrantCollection == "" {
		return nil, fmt.Errorf("qdrant_collection must not be empty")
	}
	return &cfg, nil
}
