package main

import (
	"context"
	"log"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/mq"
	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/ST1LLWATER/dekh-io/internal/upload"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	ctx := context.Background()

	store, err := storage.NewAdapter(cfg.StorageBackend, storage.Options{
		Root: cfg.StorageRoot,
	})
	if err != nil {
		log.Fatalf("failed to create storage adapter: %v", err)
	}

	mqClient, err := mq.New(ctx, mq.Config{
		URL:           cfg.RabbitMQURL,
		QueueName:     cfg.RabbitMQQueue,
		PrefetchCount: cfg.RabbitMQPrefetch,
	})
	if err != nil {
		log.Fatalf("failed to create mq client: %v", err)
	}
	defer mqClient.Close()

	statusStore, err := status.New(cfg.RedisURL, cfg.RedisKeyPrefix, cfg.RedisTTL)
	if err != nil {
		log.Fatalf("failed to create status store: %v", err)
	}
	defer statusStore.Close()

	if err := statusStore.Ping(ctx); err != nil {
		log.Fatalf("failed to ping redis: %v", err)
	}

	srv := upload.NewServer(cfg, store, mqClient, statusStore)
	log.Printf("upload service starting on %s", cfg.UploadPort)
	if err := srv.Run(); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
