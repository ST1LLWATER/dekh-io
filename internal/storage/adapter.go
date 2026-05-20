package storage

import (
	"context"
	"io"
)

type Adapter interface {
	Backend() string
	Root() string
	EnsureRoot(ctx context.Context) error
	Resolve(parts ...string) string
	EnsureVideoDir(ctx context.Context, videoID string) error
	SaveRaw(ctx context.Context, filename string, src io.Reader) (string, error)
	SaveFile(ctx context.Context, relativePath string, src io.Reader) (string, error)
	Open(ctx context.Context, relativePath string) (io.ReadCloser, error)
	Exists(ctx context.Context, relativePath string) (bool, error)
}

type Options struct {
	Root   string
	Bucket string
	Prefix string
}

func NewAdapter(backend string, opts Options) (Adapter, error) {
	switch backend {
	case "", "local", "filesystem", "file":
		return NewLocal(opts.Root)
	case "s3":
		return NewS3(opts.Bucket, opts.Prefix)
	default:
		return nil, ErrUnsupportedBackend
	}
}
