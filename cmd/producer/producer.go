package main

import (
	"context"
	"log"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/mq"
)

func main() {
	var task mq.Job

	task.ID = "1"
	task.RawPath = "home/raw/path"

	cfg, err := config.Load()

	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	ctx := context.Background()
	mqClient, err := mq.New(ctx, mq.Config{
		URL:           cfg.RabbitMQURL,
		QueueName:     cfg.RabbitMQQueue,
		PrefetchCount: cfg.RabbitMQPrefetch,
	})

	if err != nil {
		log.Fatalf("failed to create MQ connection: %v", err)
	}

	mqClient.PublishJob(ctx, task)
}
