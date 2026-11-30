package usecase

import "context"

type BusinessMetrics interface {
	RecordBusinessOutcome(operation string, success bool)
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) error
}

type FileStorage interface {
	UploadFile(ctx context.Context, key, contentType string, data []byte) error
	GetURL(ctx context.Context, key string) (string, error)
	DeleteFile(ctx context.Context, key string) error
}
