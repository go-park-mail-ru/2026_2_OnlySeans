package usecase

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	maxFilmLocationPhotos           = 20
	mapLocationsMaxLimit            = 50
	maxFilmLocationNameRunes        = 255
	maxFilmLocationDescriptionRunes = 10000
	maxFilmLocationAddressRunes     = 500
	maxFilmLocationCountryRunes     = 100
	maxFilmLocationPhotoURLBytes    = 2048
	maxFilmLocationLatitude         = 90
	maxFilmLocationLongitude        = 180
)

type FilmLocationUseCase struct {
	repo   repository.FilmLocationRepository
	logger logger.Logger
}

func NewFilmLocationUseCase(repo repository.FilmLocationRepository, appLogger logger.Logger) *FilmLocationUseCase {
	return &FilmLocationUseCase{
		repo:   repo,
		logger: appLogger,
	}
}

func (uc *FilmLocationUseCase) ListFilmLocations(ctx context.Context, filmID domain.FilmID) ([]domain.FilmLocation, error) {
	uc.logger.DebugContext(ctx, "list film locations", map[string]any{
		"film_id": filmID,
	})

	if filmID <= 0 {
		uc.logger.WarnContext(ctx, "list film locations rejected", map[string]any{
			"error": ErrInvalidFilmID.Error(),
		})

		return nil, ErrInvalidFilmID
	}

	return uc.repo.ListFilmLocations(ctx, filmID)
}

func (uc *FilmLocationUseCase) ListMapAllLocations(ctx context.Context, limit int32, offset int64) ([]domain.FilmLocation, bool, error) {
	uc.logger.DebugContext(ctx, "list map locations", map[string]any{
		"limit":  limit,
		"offset": offset,
	})

	if limit < 0 || limit > mapLocationsMaxLimit {
		uc.logger.WarnContext(ctx, "map locations limit rejected", map[string]any{
			"limit": limit,
		})

		return nil, false, fmt.Errorf("%w: invalid limit", domain.ErrInvalidFilmLocation)
	}

	if offset < 0 {
		uc.logger.WarnContext(ctx, "map locations offset rejected", map[string]any{
			"offset": offset,
		})

		return nil, false, fmt.Errorf("%w: invalid offset", domain.ErrInvalidFilmLocation)
	}

	if limit == 0 {
		limit = mapLocationsMaxLimit
	}

	locations, err := uc.repo.ListMapAllLocations(ctx, limit+1, offset)
	if err != nil {
		return nil, false, err
	}

	if len(locations) > int(limit) {
		return locations[:limit], true, nil
	}

	return locations, false, nil
}

func (uc *FilmLocationUseCase) CreateFilmLocation(ctx context.Context, location domain.FilmLocation) (*domain.FilmLocation, error) {
	uc.logger.DebugContext(ctx, "create film location", map[string]any{
		"film_id": location.FilmID,
	})

	if location.FilmID <= 0 {
		uc.logger.WarnContext(ctx, "create film location rejected", map[string]any{
			"error": ErrInvalidFilmID.Error(),
		})

		return nil, ErrInvalidFilmID
	}

	location.Name = strings.TrimSpace(location.Name)
	location.Description = strings.TrimSpace(location.Description)
	location.Address = strings.TrimSpace(location.Address)
	location.Category = strings.TrimSpace(location.Category)
	location.Country = strings.TrimSpace(location.Country)

	location.PhotoURL = strings.TrimSpace(location.PhotoURL)
	if location.PhotoURLs != nil {
		photos, err := normalizeFilmLocationPhotos(location.PhotoURLs)
		if err != nil {
			uc.logger.WarnContext(ctx, "create film location rejected", map[string]any{
				"film_id": location.FilmID,
				"error":   err.Error(),
			})

			return nil, err
		}

		location.PhotoURLs = photos
		location.PhotoURL = firstFilmLocationPhoto(photos)
	}

	if err := validateFilmLocationPatch(domain.FilmLocationPatch{
		Name:        &location.Name,
		Kind:        &location.Kind,
		Description: &location.Description,
		Address:     &location.Address,
		Category:    &location.Category,
		Country:     &location.Country,
		PhotoURL:    &location.PhotoURL,
		Coordinates: location.Coordinates,
		SortOrder:   &location.SortOrder,
	}); err != nil {
		uc.logger.WarnContext(ctx, "create film location rejected", map[string]any{
			"film_id": location.FilmID,
			"error":   err.Error(),
		})

		return nil, err
	}

	return uc.repo.CreateFilmLocation(ctx, location)
}

func (uc *FilmLocationUseCase) UpdateFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64, patch domain.FilmLocationPatch) (*domain.FilmLocation, error) {
	uc.logger.DebugContext(ctx, "update film location", map[string]any{
		"film_id":     filmID,
		"location_id": locationID,
	})

	if err := validateFilmLocationIDs(filmID, locationID); err != nil {
		uc.logger.WarnContext(ctx, "update film location rejected", map[string]any{
			"film_id":     filmID,
			"location_id": locationID,
			"error":       err.Error(),
		})

		return nil, err
	}

	if !patch.ShouldClearCoordinates() {
		patch.ClearCoordinates = nil
	}

	if patch == (domain.FilmLocationPatch{}) {
		err := fmt.Errorf("%w: update must include at least one field", domain.ErrInvalidFilmLocation)
		uc.logger.WarnContext(ctx, "update film location rejected", map[string]any{
			"film_id":     filmID,
			"location_id": locationID,
			"error":       err.Error(),
		})

		return nil, err
	}

	patch.Name = trimFilmLocationField(patch.Name)
	patch.Description = trimFilmLocationField(patch.Description)
	patch.Address = trimFilmLocationField(patch.Address)
	patch.Category = trimFilmLocationField(patch.Category)
	patch.Country = trimFilmLocationField(patch.Country)

	patch.PhotoURL = trimFilmLocationField(patch.PhotoURL)
	if patch.PhotoURLs != nil {
		photos, err := normalizeFilmLocationPhotos(*patch.PhotoURLs)
		if err != nil {
			uc.logger.WarnContext(ctx, "update film location rejected", map[string]any{
				"film_id":     filmID,
				"location_id": locationID,
				"error":       err.Error(),
			})

			return nil, err
		}

		primary := firstFilmLocationPhoto(photos)
		patch.PhotoURLs = &photos
		patch.PhotoURL = &primary
	}

	if err := validateFilmLocationPatch(patch); err != nil {
		uc.logger.WarnContext(ctx, "update film location rejected", map[string]any{
			"film_id":     filmID,
			"location_id": locationID,
			"error":       err.Error(),
		})

		return nil, err
	}

	return uc.repo.UpdateFilmLocation(ctx, filmID, locationID, patch)
}

func (uc *FilmLocationUseCase) DeleteFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64) error {
	uc.logger.DebugContext(ctx, "delete film location", map[string]any{
		"film_id":     filmID,
		"location_id": locationID,
	})

	if err := validateFilmLocationIDs(filmID, locationID); err != nil {
		uc.logger.WarnContext(ctx, "delete film location rejected", map[string]any{
			"film_id":     filmID,
			"location_id": locationID,
			"error":       err.Error(),
		})

		return err
	}

	return uc.repo.DeleteFilmLocation(ctx, filmID, locationID)
}

func validateFilmLocationIDs(filmID domain.FilmID, locationID int64) error {
	if filmID <= 0 {
		return ErrInvalidFilmID
	}

	if locationID <= 0 {
		return fmt.Errorf("%w: location id must be positive", domain.ErrInvalidFilmLocation)
	}

	return nil
}

func trimFilmLocationField(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)

	return &trimmed
}

func validateFilmLocationPatch(patch domain.FilmLocationPatch) error {
	for _, field := range []struct {
		name     string
		value    *string
		maxRunes int
	}{
		{"name", patch.Name, maxFilmLocationNameRunes},
		{"description", patch.Description, maxFilmLocationDescriptionRunes},
		{"address", patch.Address, maxFilmLocationAddressRunes},
		{"country", patch.Country, maxFilmLocationCountryRunes},
	} {
		if field.value == nil {
			continue
		}

		if strings.ContainsRune(*field.value, '\x00') || utf8.RuneCountInString(*field.value) > field.maxRunes {
			return fmt.Errorf("%w: %s is invalid or exceeds %d characters", domain.ErrInvalidFilmLocation, field.name, field.maxRunes)
		}
	}

	if patch.Name != nil && *patch.Name == "" {
		return fmt.Errorf("%w: name is required", domain.ErrInvalidFilmLocation)
	}

	if patch.Kind != nil {
		switch *patch.Kind {
		case domain.FilmLocationFilming, domain.FilmLocationStory, domain.FilmLocationBoth:
		default:
			return fmt.Errorf("%w: kind must be filming, story or both", domain.ErrInvalidFilmLocation)
		}
	}

	if patch.Category != nil {
		switch *patch.Category {
		case "", "building", "nature", "street", "set":
		default:
			return fmt.Errorf("%w: invalid location category", domain.ErrInvalidFilmLocation)
		}
	}

	if patch.PhotoURL != nil && *patch.PhotoURL != "" {
		if !validFilmLocationPhoto(*patch.PhotoURL) {
			return fmt.Errorf("%w: photo_url must be an HTTP(S) URL of up to %d bytes",
				domain.ErrInvalidFilmLocation, maxFilmLocationPhotoURLBytes)
		}
	}

	if patch.SortOrder != nil && *patch.SortOrder < 0 {
		return fmt.Errorf("%w: sort_order must be non-negative", domain.ErrInvalidFilmLocation)
	}

	if point := patch.Coordinates; point != nil {
		if patch.ShouldClearCoordinates() {
			return fmt.Errorf("%w: coordinates cannot be set and cleared together", domain.ErrInvalidFilmLocation)
		}

		if math.IsNaN(point.Latitude) || math.IsNaN(point.Longitude) ||
			math.Abs(point.Latitude) > maxFilmLocationLatitude || math.Abs(point.Longitude) > maxFilmLocationLongitude {
			return fmt.Errorf("%w: coordinates are out of range", domain.ErrInvalidFilmLocation)
		}
	}

	return nil
}

func validFilmLocationPhoto(value string) bool {
	if len(value) > maxFilmLocationPhotoURLBytes {
		return false
	}

	photo, err := url.Parse(value)

	return err == nil && photo.Hostname() != "" && (photo.Scheme == "http" || photo.Scheme == "https")
}

func normalizeFilmLocationPhotos(values []string) ([]string, error) {
	if len(values) > maxFilmLocationPhotos {
		return nil, fmt.Errorf("%w: at most %d photos", domain.ErrInvalidFilmLocation, maxFilmLocationPhotos)
	}

	photos := make([]string, 0, len(values))

	seen := make(map[string]bool, len(values))
	for i, value := range values {
		value = strings.TrimSpace(value)

		if !validFilmLocationPhoto(value) {
			return nil, fmt.Errorf("%w: photos[%d] must be an HTTP(S) URL of up to %d bytes",
				domain.ErrInvalidFilmLocation, i, maxFilmLocationPhotoURLBytes)
		}

		if !seen[value] {
			photos = append(photos, value)
			seen[value] = true
		}
	}

	return photos, nil
}

func firstFilmLocationPhoto(photos []string) string {
	if len(photos) != 0 {
		return photos[0]
	}

	return ""
}
