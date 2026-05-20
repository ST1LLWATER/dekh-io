package config

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	StorageRoot       string
	RawStorageRoot    string
	StorageBackend    string
	RabbitMQURL       string
	RabbitMQQueue     string
	RabbitMQPrefetch  int
	RedisURL          string
	RedisKeyPrefix    string
	RedisTTL          time.Duration
	UploadPort        string
	StreamPort        string
	WorkerConcurrency int
	MaxUploadSize     int64
}

func Load() (Config, error) {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	v.SetDefault("storage.root", "./storage")
	v.SetDefault("storage.raw_root", "./storage/raw")
	v.SetDefault("storage.backend", "local")
	v.SetDefault("mq.url", "amqp://guest:guest@localhost:5672/")
	v.SetDefault("mq.queue", "transcode_queue")
	v.SetDefault("mq.prefetch", 1)
	v.SetDefault("redis.url", "redis://localhost:6379")
	v.SetDefault("redis.key_prefix", "video:")
	v.SetDefault("redis.ttl", (7 * 24 * time.Hour).String())
	v.SetDefault("server.upload_port", "8080")
	v.SetDefault("server.stream_port", "8081")
	v.SetDefault("server.max_upload_size", 500<<20)
	v.SetDefault("worker.concurrency", 2)

	// Bind config keys to their deployment environment variable names.
	// These names are what docker-compose and the deployment env actually set,
	// and they don't all match the AutomaticEnv-derived names (e.g. mq.url would
	// otherwise look for MQ_URL, not RABBITMQ_URL), so bind them explicitly.
	envBindings := map[string]string{
		"storage.root":           "STORAGE_ROOT",
		"storage.raw_root":       "RAW_STORAGE_ROOT",
		"storage.backend":        "STORAGE_BACKEND",
		"mq.url":                 "RABBITMQ_URL",
		"mq.queue":               "RABBITMQ_QUEUE",
		"mq.prefetch":            "RABBITMQ_PREFETCH",
		"redis.url":              "REDIS_URL",
		"redis.key_prefix":       "REDIS_KEY_PREFIX",
		"redis.ttl":              "REDIS_TTL",
		"server.upload_port":     "UPLOAD_PORT",
		"server.stream_port":     "STREAM_PORT",
		"server.max_upload_size": "MAX_UPLOAD_SIZE",
		"worker.concurrency":     "WORKER_CONCURRENCY",
	}
	for key, env := range envBindings {
		if err := v.BindEnv(key, env); err != nil {
			return Config{}, err
		}
	}

	cfg := Config{
		StorageRoot:       v.GetString("storage.root"),
		RawStorageRoot:    v.GetString("storage.raw_root"),
		StorageBackend:    strings.ToLower(strings.TrimSpace(v.GetString("storage.backend"))),
		RabbitMQURL:       v.GetString("mq.url"),
		RabbitMQQueue:     v.GetString("mq.queue"),
		RabbitMQPrefetch:  v.GetInt("mq.prefetch"),
		RedisURL:          v.GetString("redis.url"),
		RedisKeyPrefix:    v.GetString("redis.key_prefix"),
		RedisTTL:          v.GetDuration("redis.ttl"),
		UploadPort:        v.GetString("server.upload_port"),
		StreamPort:        v.GetString("server.stream_port"),
		MaxUploadSize:     v.GetInt64("server.max_upload_size"),
		WorkerConcurrency: v.GetInt("worker.concurrency"),
	}

	if cfg.StorageRoot == "" {
		return Config{}, errors.New("storage root is required")
	}
	if cfg.RawStorageRoot == "" {
		return Config{}, errors.New("raw storage root is required")
	}
	if cfg.RabbitMQURL == "" {
		return Config{}, errors.New("rabbitmq url is required")
	}
	if cfg.RedisURL == "" {
		return Config{}, errors.New("redis url is required")
	}
	if cfg.RedisTTL <= 0 {
		return Config{}, errors.New("redis ttl must be greater than zero")
	}
	if cfg.RabbitMQPrefetch <= 0 {
		cfg.RabbitMQPrefetch = 1
	}
	if cfg.WorkerConcurrency <= 0 {
		cfg.WorkerConcurrency = 1
	}
	if cfg.StorageBackend == "" {
		cfg.StorageBackend = "local"
	}
	if cfg.RedisKeyPrefix == "" {
		cfg.RedisKeyPrefix = "video:"
	}

	return cfg, nil
}
