package storage

import (
	"context"
	"io"
	"path"
)

type S3Adapter struct {
	bucket string
	prefix string
}

func NewS3(bucket, prefix string) (*S3Adapter, error) {
	if bucket == "" {
		return nil, ErrInvalidPath
	}

	return &S3Adapter{bucket: bucket, prefix: prefix}, nil
}

func (a *S3Adapter) Backend() string { return "s3" }

func (a *S3Adapter) Root() string { return "s3://" + path.Join(a.bucket, a.prefix) }

func (a *S3Adapter) EnsureRoot(ctx context.Context) error { return ErrNotImplemented }

func (a *S3Adapter) Resolve(parts ...string) string {
	return path.Join(append([]string{a.prefix}, parts...)...)
}

func (a *S3Adapter) EnsureVideoDir(ctx context.Context, videoID string) error {
	return ErrNotImplemented
}

func (a *S3Adapter) SaveRaw(ctx context.Context, filename string, src io.Reader) (string, error) {
	return "", ErrNotImplemented
}

func (a *S3Adapter) SaveFile(ctx context.Context, relativePath string, src io.Reader) (string, error) {
	return "", ErrNotImplemented
}

func (a *S3Adapter) Open(ctx context.Context, relativePath string) (io.ReadCloser, error) {
	return nil, ErrNotImplemented
}

func (a *S3Adapter) Exists(ctx context.Context, relativePath string) (bool, error) {
	return false, ErrNotImplemented
}
