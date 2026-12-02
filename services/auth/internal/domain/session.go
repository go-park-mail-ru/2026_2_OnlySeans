package domain

import (
	"time"

	"github.com/google/uuid"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
)

type Session struct {
	ID              uuid.UUID
	UserID          UserID
	Role            accountrole.Role
	ExpiresAt       time.Time
	LastRefreshedAt time.Time
}

func NewSession(id uuid.UUID, userID UserID, role accountrole.Role, expiresAt time.Time) *Session {
	return &Session{
		ID:              id,
		UserID:          userID,
		Role:            role,
		ExpiresAt:       expiresAt,
		LastRefreshedAt: time.Now(),
	}
}

type PasswordHasher interface {
	Hash(password string) (string, error)
}

type PasswordVerifier interface {
	Verify(password, hash string) error
}
