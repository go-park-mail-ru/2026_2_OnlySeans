package domain

import (
	"errors"
	"fmt"
	"time"
)

const (
	ReleaseRegionWorld  = "world"
	ReleaseRegionRussia = "russia"

	minReleaseYear        = 1888
	maxReleaseYear        = 2200
	releaseTimezoneName   = "Europe/Moscow"
	releaseTimezoneOffset = 3 * 60 * 60

	defaultFirstReminderDays  = 7
	defaultSecondReminderDays = 3

	minReminderDays = 0
	maxReminderDays = 30

	releaseReminderHour = 9
	oneDay              = 1
)

var (
	ErrInvalidRelease       = errors.New("invalid release data")
	ErrReleaseUnavailable   = errors.New("russian premiere date is unknown or already passed")
	ErrNotificationNotFound = errors.New("notification not found")
)

var ReleaseLocation = time.FixedZone(releaseTimezoneName, releaseTimezoneOffset)

type Release struct {
	WorldPremiereDate  *time.Time
	RussiaPremiereDate *time.Time
	Film               Film
}

func (r Release) ReminderPremiere() (date time.Time, region string, ok bool) {
	if r.RussiaPremiereDate != nil {
		return *r.RussiaPremiereDate, ReleaseRegionRussia, true
	}

	if r.WorldPremiereDate != nil {
		return *r.WorldPremiereDate, ReleaseRegionWorld, true
	}

	return time.Time{}, "", false
}

type ReleaseFilter struct {
	Region   string
	From     time.Time
	To       time.Time
	FilmID   FilmID
	GenreID  GenreID
	Limit    int
	Offset   int
	Featured bool
}

func NormalizeReminderDays(days []int) ([]int, error) {
	if days == nil {
		return []int{defaultFirstReminderDays, defaultSecondReminderDays}, nil
	}

	if len(days) == 0 {
		return nil, ErrInvalidRelease
	}

	seen := make(map[int]bool, len(days))

	for _, day := range days {
		if day < minReminderDays || day > maxReminderDays {
			return nil, ErrInvalidRelease
		}

		if seen[day] {
			return nil, ErrInvalidRelease
		}

		seen[day] = true
	}

	return days, nil
}

type ReleaseInput struct {
	WorldPremiereDate     *string
	RussiaPremiereDate    *string
	WorldPremiereDateSet  bool
	RussiaPremiereDateSet bool
}

func ParseReleaseDate(value string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, value)
	if err != nil || date.Year() < minReleaseYear || date.After(time.Date(maxReleaseYear, time.January, 1, 0, 0, 0, 0, time.UTC)) {
		return time.Time{}, ErrInvalidRelease
	}

	return date, nil
}

func ParseReleaseRangeEnd(value string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, value)
	upper := time.Date(maxReleaseYear, time.January, 2, 0, 0, 0, 0, time.UTC)

	if err != nil || date.Year() < minReleaseYear || date.After(upper) {
		return time.Time{}, ErrInvalidRelease
	}

	return date, nil
}

func (in ReleaseInput) Validate() error {
	if !in.WorldPremiereDateSet && !in.RussiaPremiereDateSet {
		return ErrInvalidRelease
	}

	if in.WorldPremiereDate != nil {
		if !in.WorldPremiereDateSet {
			return ErrInvalidRelease
		}

		if _, err := ParseReleaseDate(*in.WorldPremiereDate); err != nil {
			return err
		}
	}

	if in.RussiaPremiereDate != nil {
		if !in.RussiaPremiereDateSet {
			return ErrInvalidRelease
		}

		if _, err := ParseReleaseDate(*in.RussiaPremiereDate); err != nil {
			return err
		}
	}

	return nil
}

type ReleaseReminderCandidate struct {
	AccountID          int64
	FilmID             FilmID
	Title              string
	WorldPremiereDate  *time.Time
	RussiaPremiereDate *time.Time
	ReleaseRevision    int64
	RemindBeforeDays   []int
}

type Notification struct {
	ID               int64
	Message          string
	IsRead           bool
	CreatedAt        time.Time
	FilmID           *int64
	Type             *string
	ReleaseRevision  *int64
	RemindBeforeDays *int
	SupersededAt     *time.Time
	FirstShownAt     *time.Time
	ExpiresAt        *time.Time
	DismissedAt      *time.Time
}

func (c ReleaseReminderCandidate) ReminderMessage(now time.Time) (string, error) {
	release := Release{WorldPremiereDate: c.WorldPremiereDate, RussiaPremiereDate: c.RussiaPremiereDate}

	date, region, available := release.ReminderPremiere()
	if !available {
		return "", ErrReleaseUnavailable
	}

	location, err := time.LoadLocation(releaseTimezoneName)
	if err != nil {
		return "", err
	}

	year, month, day := date.Date()
	todayYear, todayMonth, todayDay := now.In(location).Date()
	premiereDay := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	today := time.Date(todayYear, todayMonth, todayDay, 0, 0, 0, 0, time.UTC)

	remainingDays := int(premiereDay.Sub(today) / (24 * time.Hour))
	if remainingDays < 0 {
		return "", ErrReleaseUnavailable
	}

	if remainingDays == 0 {
		if region == ReleaseRegionRussia {
			return fmt.Sprintf("Сегодня премьера фильма «%s» в России.", c.Title), nil
		}

		return fmt.Sprintf("Сегодня мировая премьера фильма «%s».", c.Title), nil
	}

	prefix := "Мировая премьера фильма"
	if region == ReleaseRegionRussia {
		prefix = "Премьера фильма в России"
	}

	return fmt.Sprintf("%s «%s» через %d дн. (%s).", prefix, c.Title, remainingDays, date.Format("02.01.2006")), nil
}

func ReleaseReminderAt(premiereDate time.Time, beforeDays int) (time.Time, error) {
	if premiereDate.IsZero() {
		return time.Time{}, ErrInvalidRelease
	}

	if beforeDays < minReminderDays || beforeDays > maxReminderDays {
		return time.Time{}, ErrInvalidRelease
	}

	location, err := time.LoadLocation(releaseTimezoneName)
	if err != nil {
		return time.Time{}, err
	}

	year, month, day := premiereDate.Date()
	premiereMorning := time.Date(year, month, day, releaseReminderHour, 0, 0, 0, location)
	reminderAt := premiereMorning.AddDate(0, 0, -beforeDays)

	return reminderAt, nil
}

func LatestDueReminder(premiereDate time.Time, days []int, now time.Time) (int, bool, error) {
	normalizedDays, err := NormalizeReminderDays(days)
	if err != nil {
		return 0, false, err
	}

	premiereMorning, err := ReleaseReminderAt(premiereDate, 0)
	if err != nil {
		return 0, false, err
	}

	year, month, day := premiereMorning.Date()
	premiereMidnight := time.Date(year, month, day, 0, 0, 0, 0, premiereMorning.Location())
	endsAt := premiereMidnight.AddDate(0, 0, oneDay)

	if !now.Before(endsAt) {
		return 0, false, nil
	}

	var selectedDay int
	var selectedAt time.Time
	var found bool

	for _, day := range normalizedDays {
		reminderAt, err := ReleaseReminderAt(premiereDate, day)
		if err != nil {
			return 0, false, err
		}

		if reminderAt.After(now) {
			continue
		}

		if !found || reminderAt.After(selectedAt) {
			selectedDay = day
			selectedAt = reminderAt
			found = true
		}
	}

	return selectedDay, found, nil
}
