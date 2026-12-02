package s3

import (
	"context"
	"errors"
	"io"
)

type objectStorage interface {
	Upload(ctx context.Context, key, contentType string, body io.ReadSeeker) error
	DeleteFile(ctx context.Context, key string) error
}

type PosterStorage struct {
	storage objectStorage
}

func NewPosterStorage(storage objectStorage) (*PosterStorage, error) {
	if storage == nil {
		return nil, errors.New("poster object storage is required")
	}

	return &PosterStorage{
		storage: storage,
	}, nil
}

func (s *PosterStorage) Upload(ctx context.Context, key, contentType string, body io.ReadSeeker) error {
	return s.storage.Upload(ctx, key, contentType, body)
}

func (s *PosterStorage) Delete(ctx context.Context, key string) error {
	return s.storage.DeleteFile(ctx, key)
}
