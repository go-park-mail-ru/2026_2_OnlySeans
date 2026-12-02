package s3

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	shareds3 "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/s3"
)

type FileStorage struct {
	storage avatarStorage
}

type avatarStorage interface {
	UploadFile(ctx context.Context, key, contentType string, data []byte) error
	CheckObject(ctx context.Context, key string) error
	DeleteFile(ctx context.Context, key string) error
}

func NewFileStorage(storage avatarStorage) *FileStorage {
	return &FileStorage{
		storage: storage,
	}
}

func (s *FileStorage) UploadFile(
	ctx context.Context,
	key, contentType string,
	data []byte,
) error {
	return s.storage.UploadFile(ctx, key, contentType, data)
}

func (s *FileStorage) CheckObject(ctx context.Context, key string) error {
	err := s.storage.CheckObject(ctx, key)
	if errors.Is(err, shareds3.ErrFileNotFound) {
		return fmt.Errorf("check avatar object: %w: %w", domain.ErrFileNotFound, err)
	}

	return err
}

func (s *FileStorage) DeleteFile(ctx context.Context, key string) error {
	return s.storage.DeleteFile(ctx, key)
}
