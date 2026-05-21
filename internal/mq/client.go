package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrClosed = errors.New("mq client is closed")

type Config struct {
	URL           string
	QueueName     string
	PrefetchCount int
}

type Job struct {
	ID      string `json:"id"`
	RawPath string `json:"rawPath"`
}

type Client struct {
	mu        sync.RWMutex
	cfg       Config
	conn      *amqp.Connection
	chPool    chan *amqp.Channel
	queueName string
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.URL == "" {
		return nil, fmt.Errorf("mq url is required")
	}
	if cfg.QueueName == "" {
		cfg.QueueName = "transcode_queue"
	}
	if cfg.PrefetchCount <= 0 {
		cfg.PrefetchCount = 1
	}

	client := &Client{cfg: cfg, chPool: make(chan *amqp.Channel, 10)}
	if err := client.connect(ctx); err != nil {
		return nil, err
	}

	return client, nil
}

func (c *Client) connect(ctx context.Context) error {
	const retryDelay = 2 * time.Second
	const maxRetries = 15
	attempt := 0

	for {

		if attempt >= maxRetries {
			return fmt.Errorf("max retries reached while connecting to RabbitMQ")
		}

		attempt++
		conn, err := amqp.Dial(c.cfg.URL)

		if err != nil {
			fmt.Printf("Failed to connect to RabbitMQ: %v. Retrying in %v...\n", err, retryDelay)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * retryDelay):
				continue
			}
		}

		channel, err := conn.Channel()

		if err != nil {
			fmt.Printf("Failed to create channel: %v. Retrying...", err)
			_ = conn.Close()

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * retryDelay):
				continue
			}
		}

		queue, err := channel.QueueDeclare(
			c.cfg.QueueName,
			true,
			false,
			false,
			false,
			nil,
		)
		if err != nil {
			fmt.Printf("Failed to create channel: %v. Retrying...", err)
			_ = conn.Close()
			_ = channel.Close()

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * retryDelay):
				continue
			}
		}

		for i := 0; i < 10; i++ {
			ch, err := conn.Channel()

			if err != nil {
				_ = conn.Close()
				_ = channel.Close()
				return err
			}

			if err := ch.Qos(c.cfg.PrefetchCount, 0, false); err != nil {
				_ = ch.Close()
				_ = conn.Close()
				_ = channel.Close()
				return err
			}

			c.chPool <- ch

		}

		c.mu.Lock()
		c.conn = conn
		c.queueName = queue.Name
		c.mu.Unlock()

		_ = channel.Close()

		return nil
	}
}

func (c *Client) Reconnect(ctx context.Context) error {
	c.mu.Lock()
	connection := c.conn
	c.conn = nil
	c.mu.Unlock()

	for {
		select {
		case ch := <-c.chPool:
			_ = ch.Close()
		default:
			goto done
		}
	}

done:

	if connection != nil {
		_ = connection.Close()
	}

	return c.connect(ctx)
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var err error

	for {
		select {
		case ch := <-c.chPool:
			if closeErr := ch.Close(); err == nil {
				err = closeErr
			}
		default:
			goto done
		}
	}

done:

	if c.conn != nil {
		if closeErr := c.conn.Close(); err == nil {
			err = closeErr
		}
		c.conn = nil
	}

	return err
}

func (c *Client) PublishJob(ctx context.Context, job Job) error {
	body, err := json.Marshal(job)
	if err != nil {
		return err
	}

	c.mu.RLock()
	queueName := c.queueName
	c.mu.RUnlock()

	channel := <-c.chPool
	defer func() { c.chPool <- channel }()

	if channel == nil {
		return ErrClosed
	}

	return channel.PublishWithContext(ctx, "", queueName, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
}

func (c *Client) Consume() (<-chan amqp.Delivery, error) {
	c.mu.RLock()
	conn := c.conn
	queueName := c.queueName
	prefetch := c.cfg.PrefetchCount
	c.mu.RUnlock()

	channel, err := conn.Channel()
	if err != nil {
		return nil, err
	}

	if channel == nil {
		return nil, ErrClosed
	}

	if err := channel.Qos(prefetch, 0, false); err != nil {
		_ = channel.Close()
		return nil, err
	}

	delivery, err := channel.Consume(queueName, "", false, false, false, false, nil)
	if err != nil {
		_ = channel.Close()
		return nil, err
	}

	return delivery, nil
}

func (c *Client) QueueName() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.queueName
}
