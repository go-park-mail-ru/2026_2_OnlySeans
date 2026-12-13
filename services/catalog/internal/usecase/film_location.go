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
)

const (
	maxFilmLocationPhotos           = 20
	PublishedLocationsPageSize      = 50
	maxFilmLocationNameRunes        = 255
	maxFilmLocationDescriptionRunes = 10000
	maxFilmLocationAddressRunes     = 500
	maxFilmLocationCountryRunes     = 100
	maxFilmLocationPhotoURLRunes    = 2048
	maxFilmLocationLatitude         = 90
	maxFilmLocationLongitude        = 180
)

type FilmLocationUseCase struct {
	repo repository.FilmLocationRepository
}

func NewFilmLocationUseCase(repo repository.FilmLocationRepository) *FilmLocationUseCase {
	return &FilmLocationUseCase{repo: repo}
}

func (uc *FilmLocationUseCase) ListFilmLocations(ctx context.Context, filmID domain.FilmID, includeDrafts bool) ([]domain.FilmLocation, error) {
	if filmID <= 0 {
		return nil, ErrInvalidFilmID
	}

	return uc.repo.ListFilmLocations(ctx, filmID, includeDrafts)
}

func (uc *FilmLocationUseCase) ListPublishedLocations(ctx context.Context, afterID int64) ([]domain.FilmLocation, error) {
	if afterID < 0 {
		return nil, fmt.Errorf("%w: invalid cursor", domain.ErrInvalidFilmLocation)
	}

	return uc.repo.ListPublishedLocations(ctx, afterID, PublishedLocationsPageSize+1)
}

func (uc *FilmLocationUseCase) CreateFilmLocation(ctx context.Context, location domain.FilmLocation) (domain.FilmLocation, error) {
	if location.FilmID <= 0 {
		return domain.FilmLocation{}, ErrInvalidFilmID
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
			return domain.FilmLocation{}, err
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
		return domain.FilmLocation{}, err
	}

	return uc.repo.CreateFilmLocation(ctx, location)
}

func (uc *FilmLocationUseCase) UpdateFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64, patch domain.FilmLocationPatch) (domain.FilmLocation, error) {
	if err := validateFilmLocationIDs(filmID, locationID); err != nil {
		return domain.FilmLocation{}, err
	}

	if patch == (domain.FilmLocationPatch{}) {
		return domain.FilmLocation{}, fmt.Errorf("%w: update must include at least one field", domain.ErrInvalidFilmLocation)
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
			return domain.FilmLocation{}, err
		}

		primary := firstFilmLocationPhoto(photos)
		patch.PhotoURLs = &photos
		patch.PhotoURL = &primary
	}

	if err := validateFilmLocationPatch(patch); err != nil {
		return domain.FilmLocation{}, err
	}

	return uc.repo.UpdateFilmLocation(ctx, filmID, locationID, patch)
}

func (uc *FilmLocationUseCase) DeleteFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64) error {
	if err := validateFilmLocationIDs(filmID, locationID); err != nil {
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
		{"photo_url", patch.PhotoURL, maxFilmLocationPhotoURLRunes},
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
			return fmt.Errorf("%w: photo_url must be an HTTP(S) URL", domain.ErrInvalidFilmLocation)
		}
	}

	if patch.SortOrder != nil && *patch.SortOrder < 0 {
		return fmt.Errorf("%w: sort_order must be non-negative", domain.ErrInvalidFilmLocation)
	}

	if point := patch.Coordinates; point != nil {
		if patch.ClearCoordinates {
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
		if utf8.RuneCountInString(value) > maxFilmLocationPhotoURLRunes || !validFilmLocationPhoto(value) {
			return nil, fmt.Errorf("%w: photos[%d] must be an HTTP(S) URL of up to %d characters",
				domain.ErrInvalidFilmLocation, i, maxFilmLocationPhotoURLRunes)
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
