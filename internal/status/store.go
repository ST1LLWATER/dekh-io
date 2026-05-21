package status

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrNotFound = errors.New("status not found")

type Store struct {
	client    *redis.Client
	keyPrefix string
	ttl       time.Duration
}

func New(redisURL, keyPrefix string, ttl time.Duration) (*Store, error) {
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}

	client := redis.NewClient(options)
	store := &Store{
		client:    client,
		keyPrefix: normalizePrefix(keyPrefix),
		ttl:       ttl,
	}

	return store, nil
}

func (s *Store) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

func (s *Store) Close() error {
	return s.client.Close()
}

func (s *Store) Key(videoID string) string {
	return s.keyPrefix + videoID + ":status"
}

func (s *Store) SetStatus(ctx context.Context, videoID, value string) error {
	return s.client.Set(ctx, s.Key(videoID), value, s.ttl).Err()
}

func (s *Store) GetStatus(ctx context.Context, videoID string) (string, error) {
	value, err := s.client.Get(ctx, s.Key(videoID)).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	return value, nil
}

func normalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "video:"
	}
	if !strings.HasSuffix(prefix, ":") {
		prefix += ":"
	}

	return prefix
}
