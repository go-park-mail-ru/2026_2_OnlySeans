package repository

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
)

type PrivacyRepository interface {
	ProfileIdentity(context.Context, int64) (domain.ProfileIdentity, error)
	SetProfilePrivacy(context.Context, int64, bool) error
	ProfileSection(context.Context, int64, int64, string, int, int) (domain.ProfileSection, error)
}
