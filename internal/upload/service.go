package upload

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"path/filepath"
	"strings"

	"github.com/ST1LLWATER/dekh-io/internal/mq"
	"github.com/ST1LLWATER/dekh-io/internal/storage"
	"github.com/google/uuid"
)

var ErrInvalidFileType = errors.New("invalid file type")

type Publisher interface {
	PublishJob(ctx context.Context, job mq.Job) error
}

type StatusStore interface {
	SetStatus(ctx context.Context, videoID, value string) error
	GetStatus(ctx context.Context, videoID string) (string, error)
}

type Service struct {
	store       storage.Adapter
	publisher   Publisher
	statusStore StatusStore
}

func NewService(store storage.Adapter, publisher Publisher, statusStore StatusStore) *Service {
	return &Service{
		store:       store,
		publisher:   publisher,
		statusStore: statusStore,
	}
}

type UploadResult struct {
	ID     string
	Status string
}

func (s *Service) UploadVideo(ctx context.Context, file multipart.File, header *multipart.FileHeader) (*UploadResult, error) {
	contentType := header.Header.Get("Content-Type")
	if !isVideoContentType(contentType) {
		return nil, fmt.Errorf("%w: %q, expected video/*", ErrInvalidFileType, contentType)
	}

	id := uuid.New().String()
	filename := id + extOrDefault(header.Filename, ".mp4")
	log.Printf("upload original_filename=%q stored_filename=%q", header.Filename, filename)

	rawPath, err := s.store.SaveRaw(ctx, filename, file)
	if err != nil {
		return nil, fmt.Errorf("save raw file: %w", err)
	}

	if err := s.statusStore.SetStatus(ctx, id, "processing"); err != nil {
		return nil, fmt.Errorf("set status: %w", err)
	}

	job := mq.Job{
		ID:      id,
		RawPath: rawPath,
	}
	if err := s.publisher.PublishJob(ctx, job); err != nil {
		return nil, fmt.Errorf("publish job: %w", err)
	}

	return &UploadResult{ID: id, Status: "processing"}, nil
}

func (s *Service) GetStatus(ctx context.Context, id string) (string, error) {
	return s.statusStore.GetStatus(ctx, id)
}

func isVideoContentType(ct string) bool {
	ct = strings.TrimSpace(strings.ToLower(ct))
	return strings.HasPrefix(ct, "video/")
}

func extOrDefault(filename, defaultExt string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return defaultExt
	}
	return ext
}
