package usecase

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

func logFailure(ctx context.Context, appLogger logger.Logger, message string, err error, fields map[string]any) {
	fields["error"] = err

	switch {
	case errors.Is(err, domain.ErrFilmNotFound), errors.Is(err, domain.ErrReviewNotFound):
		appLogger.DebugContext(ctx, message, fields)
	case errors.Is(err, domain.ErrReviewExists), errors.Is(err, domain.ErrForbidden), errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrVersionConflict):
		appLogger.WarnContext(ctx, message, fields)
	default:
		appLogger.ErrorContext(ctx, message, fields)
	}
}

func logValidation(ctx context.Context, appLogger logger.Logger, message string, err error, fields map[string]any) {
	fields["error"] = err
	appLogger.WarnContext(ctx, message, fields)
}
