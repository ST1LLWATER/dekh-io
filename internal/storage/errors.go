package storage

import "errors"

var (
	ErrUnsupportedBackend = errors.New("unsupported storage backend")
	ErrNotImplemented     = errors.New("storage backend not implemented")
	ErrInvalidPath        = errors.New("invalid storage path")
)
