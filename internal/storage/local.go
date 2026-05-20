package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
)

type LocalAdapter struct {
	root string
}

func NewLocal(root string) (*LocalAdapter, error) {
	if root == "" {
		return nil, ErrInvalidPath
	}

	a := &LocalAdapter{root: filepath.Clean(root)}
	if err := a.EnsureRoot(context.Background()); err != nil {
		return nil, err
	}

	return a, nil
}

func (a *LocalAdapter) Backend() string {
	return "local"
}

func (a *LocalAdapter) Root() string {
	return a.root
}

func (a *LocalAdapter) EnsureRoot(ctx context.Context) error {
	return os.MkdirAll(a.root, 0o755)
}

func (a *LocalAdapter) Resolve(parts ...string) string {
	values := append([]string{a.root}, parts...)
	return filepath.Join(values...)
}

func (a *LocalAdapter) EnsureVideoDir(ctx context.Context, videoID string) error {
	return os.MkdirAll(a.Resolve(videoID), 0o755)
}

func (a *LocalAdapter) SaveRaw(ctx context.Context, filename string, src io.Reader) (string, error) {
	return a.SaveFile(ctx, filepath.Join("raw", filename), src)
}

func (a *LocalAdapter) SaveFile(ctx context.Context, relativePath string, src io.Reader) (string, error) {
	if relativePath == "" {
		return "", ErrInvalidPath
	}

	targetPath := a.Resolve(relativePath)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return "", err
	}

	file, err := os.Create(targetPath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if _, err := io.Copy(file, src); err != nil {
		return "", err
	}

	return targetPath, nil
}

func (a *LocalAdapter) Open(ctx context.Context, relativePath string) (io.ReadCloser, error) {
	if relativePath == "" {
		return nil, ErrInvalidPath
	}

	return os.Open(a.Resolve(relativePath))
}

func (a *LocalAdapter) Exists(ctx context.Context, relativePath string) (bool, error) {
	if relativePath == "" {
		return false, ErrInvalidPath
	}

	_, err := os.Stat(a.Resolve(relativePath))
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}

	return false, err
}
