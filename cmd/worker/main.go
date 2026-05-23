package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/ST1LLWATER/dekh-io/internal/config"
	"github.com/ST1LLWATER/dekh-io/internal/mq"
	"github.com/ST1LLWATER/dekh-io/internal/status"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/ST1LLWATER/dekh-io/internal/transcoder"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	// Create a context that cancels when the OS sends SIGINT (Ctrl+C) or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Load configuration from environment variables.
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Connect to RabbitMQ.
	mqClient, err := mq.New(ctx, mq.Config{
		URL:           cfg.RabbitMQURL,
		QueueName:     cfg.RabbitMQQueue,
		PrefetchCount: cfg.RabbitMQPrefetch,
	})
	if err != nil {
		log.Fatalf("failed to create mq client: %v", err)
	}
	defer mqClient.Close()

	// Connect to Redis for status tracking.
	statusStore, err := status.New(cfg.RedisURL, cfg.RedisKeyPrefix, cfg.RedisTTL)
	if err != nil {
		log.Fatalf("failed to create status store: %v", err)
	}
	defer statusStore.Close()

	if err := statusStore.Ping(ctx); err != nil {
		log.Fatalf("failed to ping redis: %v", err)
	}

	// Create storage adapter so the worker can resolve output paths.
	store, err := storage.NewAdapter(cfg.StorageBackend, storage.Options{
		Root: cfg.StorageRoot,
	})
	if err != nil {
		log.Fatalf("failed to create storage adapter: %v", err)
	}

	log.Println("worker started, waiting for jobs...")

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()

		// Start consuming messages from the transcode_queue.
		deliveries, err := mqClient.Consume()
		if err != nil {
			log.Fatalf("failed to start consumer: %v", err)
		}

		// Loop over deliveries. This blocks when the queue is empty.
		// The loop only exits when the deliveries channel is closed
		// (which happens when mqClient.Close() is called during shutdown).
		for delivery := range deliveries {
			var job mq.Job
			if err := json.Unmarshal(delivery.Body, &job); err != nil {
				log.Printf("bad job body: %v", err)
				delivery.Nack(false, false) // reject permanently — don't requeue garbage
				continue
			}

			log.Printf("processing job: id=%s path=%s", job.ID, job.RawPath)

			// Determine where the transcoded output should live.
			// Spec layout: /storage/{uuid}/master.m3u8 + renditions
			outputDir := filepath.Join(cfg.StorageRoot, job.ID)
			if err := store.EnsureVideoDir(ctx, job.ID); err != nil {
				log.Printf("failed to create output dir: %v", err)
				markFailed(statusStore, delivery, job.ID)
				continue
			}

			// Run FFmpeg to generate all HLS renditions.
			if err := transcoder.Transcode(ctx, job.RawPath, outputDir); err != nil {
				log.Printf("transcode failed: %v", err)
				markFailed(statusStore, delivery, job.ID)
				continue
			}

			// Success: update Redis status and acknowledge the message.
			if err := statusStore.SetStatus(ctx, job.ID, "ready"); err != nil {
				log.Printf("failed to set ready status: %v", err)
				// Even if Redis fails here, the video is transcoded.
				// We still ack so the job isn't retried indefinitely.
			}

			if err := delivery.Ack(false); err != nil {
				log.Printf("failed to ack message: %v", err)
			} else {
				log.Printf("job completed: id=%s", job.ID)
			}
		}
	}()

	// Block until the OS signals shutdown.
	<-ctx.Done()
	log.Println("worker shutting down...")

	// Close the MQ connection to unblock the consumer goroutine.
	mqClient.Close()

	// Wait for the goroutine to finish its current job before exiting.
	wg.Wait()
}

// markFailed updates Redis to "failed" and negatively acknowledges the MQ message.
// requeue=false prevents infinite retry loops on permanently broken videos.
func markFailed(statusStore *status.Store, delivery amqp.Delivery, videoID string) {
	ctx := context.Background()
	if err := statusStore.SetStatus(ctx, videoID, "failed"); err != nil {
		log.Printf("failed to set failed status: %v", err)
	}
	if err := delivery.Nack(false, false); err != nil {
		log.Printf("failed to nack message: %v", err)
	}
}
