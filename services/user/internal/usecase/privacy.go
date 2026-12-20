package usecase

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

func traceProfile(ctx context.Context, appLogger logger.Logger, operation string, fields map[string]any) func(error) {
	appLogger.DebugContext(ctx, operation+" started", fields)

	return func(err error) {
		switch {
		case err == nil:
			fields["outcome"] = "success"
			appLogger.InfoContext(ctx, operation+" completed", fields)
		case errors.Is(err, domain.ErrProfileClosed):
			fields["outcome"] = "private_profile"
			appLogger.InfoContext(ctx, operation+" denied", fields)
		case errors.Is(err, domain.ErrUserNotFound), errors.Is(err, domain.ErrInvalidProfileRequest):
			fields["outcome"] = "invalid_or_missing_profile"
			appLogger.InfoContext(ctx, operation+" rejected", fields)
		default:
			fields["outcome"] = "internal_error"
			appLogger.ErrorContext(ctx, operation+" failed", fields)
		}
	}
}
