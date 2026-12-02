package domain

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
)

type User struct {
	ID             int64
	Email          string
	Username       string
	PasswordHash   string
	Role           accountrole.Role
	AvatarFilename *string
	CreatedAt      time.Time
}
