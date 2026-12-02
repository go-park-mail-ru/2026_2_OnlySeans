package domain

import "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"

type UserID int64

type User struct {
	ID           UserID
	Role         accountrole.Role
	PasswordHash string
}
