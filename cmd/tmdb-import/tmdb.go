package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var errTMDBAuth = errors.New("TMDB rejected the API read access token")

type tmdbClient struct {
	baseURL string
	token   string
	http    *http.Client
}

type tmdbSearchPage struct {
	Results    []tmdbSearchResult `json:"results"`
	TotalPages int                `json:"total_pages"`
}

type tmdbSearchResult struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Original     string `json:"original_title"`
	ReleaseDate  string `json:"release_date"`
	Name         string `json:"name"`
	OriginalName string `json:"original_name"`
	FirstAirDate string `json:"first_air_date"`
}

type tmdbKeyword struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (c tmdbClient) matchIDs(ctx context.Context, film catalogFilm) ([]int64, error) {
	mediaType, yearParam, err := tmdbMediaType(film.filmType)
	if err != nil {
		return nil, err
	}

	year := strconv.Itoa(film.year)

	titles := []string{strings.TrimSpace(film.title)}
	if original := strings.TrimSpace(film.originalTitle.String); original != "" && normalizeTitle(original) != normalizeTitle(film.title) {
		titles = append(titles, original)
	}

	matched := make(map[int64]struct{})

	for _, title := range titles {
		query := url.Values{"query": {title}, "language": {"ru-RU"}, yearParam: {year}}

		lastPage := 1
		for page := 1; page <= lastPage; page++ {
			query.Set("page", strconv.Itoa(page))

			var response tmdbSearchPage
			if err := c.get(ctx, "/search/"+mediaType, query, &response); err != nil {
				return nil, err
			}

			if response.Results == nil || response.TotalPages < 0 || response.TotalPages > 500 {
				return nil, errors.New("TMDB search returned invalid results or too many pages to determine a unique match")
			}

			lastPage = response.TotalPages
			for _, result := range response.Results {
				if result.matches(mediaType, year, titles) {
					matched[result.ID] = struct{}{}
				}
			}
		}
	}

	ids := make([]int64, 0, len(matched))
	for id := range matched {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	return ids, nil
}

func (r tmdbSearchResult) matches(mediaType, year string, titles []string) bool {
	title, original, date := r.Title, r.Original, r.ReleaseDate
	if mediaType == "tv" {
		title, original, date = r.Name, r.OriginalName, r.FirstAirDate
	}

	if r.ID <= 0 || !strings.HasPrefix(date, year+"-") {
		return false
	}

	title, original = normalizeTitle(title), normalizeTitle(original)

	return slices.ContainsFunc(titles, func(value string) bool {
		normalized := normalizeTitle(value)
		return normalized != "" && (normalized == title || normalized == original)
	})
}

func normalizeTitle(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " "))
}

func (c tmdbClient) keywords(ctx context.Context, film catalogFilm) ([]tmdbKeyword, error) {
	mediaType, _, err := tmdbMediaType(film.filmType)
	if err != nil {
		return nil, err
	}
	var response struct {
		ID       int64         `json:"id"`
		Keywords []tmdbKeyword `json:"keywords"`
		Results  []tmdbKeyword `json:"results"`
	}

	path := fmt.Sprintf("/%s/%d/keywords", mediaType, film.tmdbID.Int64)
	if err := c.get(ctx, path, nil, &response); err != nil {
		return nil, err
	}

	keywords := response.Keywords
	if mediaType == "tv" {
		keywords = response.Results
	}

	if response.ID != film.tmdbID.Int64 || keywords == nil {
		return nil, errors.New("TMDB returned an unexpected keyword response")
	}

	for i := range keywords {
		keywords[i].Name = strings.TrimSpace(keywords[i].Name)
		if keywords[i].ID <= 0 || keywords[i].Name == "" {
			return nil, errors.New("TMDB returned an invalid keyword")
		}
	}
	// Use a consistent lock order when concurrent imports share keywords.
	slices.SortStableFunc(keywords, func(a, b tmdbKeyword) int { return cmp.Compare(a.ID, b.ID) })

	return slices.CompactFunc(keywords, func(a, b tmdbKeyword) bool { return a.ID == b.ID }), nil
}

func tmdbMediaType(filmType string) (mediaType, yearParam string, err error) {
	switch filmType {
	case "movie":
		return "movie", "primary_release_year", nil
	case "series":
		return "tv", "first_air_date_year", nil
	default:
		return "", "", fmt.Errorf("unsupported catalog film type %q", filmType)
	}
}

func (c tmdbClient) get(ctx context.Context, path string, query url.Values, result any) error {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build TMDB request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	const attempts = 3

	for attempt := 1; ; attempt++ {
		res, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("request TMDB: %w", err)
		}

		if res.StatusCode == http.StatusOK {
			err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(result)
			_ = res.Body.Close()

			if err != nil {
				return fmt.Errorf("decode TMDB response: %w", err)
			}

			return nil
		}

		_ = res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%w (HTTP %d)", errTMDBAuth, res.StatusCode)
		}

		delay := retryDelay(res.Header.Get("Retry-After"), time.Duration(attempt)*time.Second)
		if attempt == attempts || (res.StatusCode != http.StatusTooManyRequests && res.StatusCode < 500) || delay > time.Minute {
			return fmt.Errorf("TMDB %s returned HTTP %d", path, res.StatusCode)
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func retryDelay(value string, fallback time.Duration) time.Duration {
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(seconds) * time.Second
	}

	if until, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(until))
	}

	return fallback
}
