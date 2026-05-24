package main

import (
	"context"
	"log"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/ST1LLWATER/dekh-io/internal/stream"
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

	statusStore, err := status.New(cfg.RedisURL, cfg.RedisKeyPrefix, cfg.RedisTTL)
	if err != nil {
		log.Fatalf("failed to create status store: %v", err)
	}
	defer statusStore.Close()

	if err := statusStore.Ping(ctx); err != nil {
		log.Fatalf("failed to ping redis: %v", err)
	}

	srv := stream.NewServer(cfg, store, statusStore)
	log.Printf("stream service starting on %s", cfg.StreamPort)
	if err := srv.Run(); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
