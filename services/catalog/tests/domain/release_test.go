package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

func TestReminderMessageUsesCalendarDatesAndRegion(t *testing.T) {
	world := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	russia := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	candidate := domain.ReleaseReminderCandidate{Title: "Фильм", WorldPremiereDate: &world, RussiaPremiereDate: &russia}
	now := time.Date(2026, 12, 30, 22, 30, 0, 0, time.UTC)
	message, err := candidate.ReminderMessage(now)
	require.NoError(t, err)
	require.Contains(t, message, "через 1 дн.")
	require.Contains(t, message, "России")
	message, err = candidate.ReminderMessage(now.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Contains(t, message, "Сегодня")

	candidate.RussiaPremiereDate = nil
	message, err = candidate.ReminderMessage(now)
	require.NoError(t, err)
	require.Contains(t, message, "мировая")

	_, err = candidate.ReminderMessage(now.AddDate(0, 0, 1))
	require.ErrorIs(t, err, domain.ErrReleaseUnavailable)

	candidate.WorldPremiereDate = nil
	_, err = candidate.ReminderMessage(now)
	require.ErrorIs(t, err, domain.ErrReleaseUnavailable)
}

func TestReminderPremiere(t *testing.T) {
	russia := time.Date(2026, time.December, 13, 0, 0, 0, 0, time.UTC)
	world := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		input  domain.Release
		date   time.Time
		region string
		ok     bool
	}{
		{
			name:   "prefers Russia even when world premiere is later",
			input:  domain.Release{RussiaPremiereDate: &russia, WorldPremiereDate: &world},
			date:   russia,
			region: domain.ReleaseRegionRussia,
			ok:     true,
		},
		{
			name:   "Russia only",
			input:  domain.Release{RussiaPremiereDate: &russia},
			date:   russia,
			region: domain.ReleaseRegionRussia,
			ok:     true,
		},
		{
			name:   "falls back to world",
			input:  domain.Release{WorldPremiereDate: &world},
			date:   world,
			region: domain.ReleaseRegionWorld,
			ok:     true,
		},
		{name: "both dates absent"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, region, ok := tt.input.ReminderPremiere()
			require.Equal(t, tt.date, date)
			require.Equal(t, tt.region, region)
			require.Equal(t, tt.ok, ok)
		})
	}
}

func TestNormalizeReminderDays(t *testing.T) {
	tests := []struct {
		name string
		days []int
		want []int
	}{
		{name: "missing uses defaults", want: []int{7, 3}},
		{name: "valid days retain order", days: []int{7, 0, 3, 30, 1}, want: []int{7, 0, 3, 30, 1}},
		{name: "explicitly empty", days: []int{}},
		{name: "negative day", days: []int{7, -1}},
		{name: "above maximum", days: []int{30, 31}},
		{name: "duplicate nonadjacent day", days: []int{7, 3, 7}},
		{name: "duplicate zero", days: []int{0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NormalizeReminderDays(tt.days)
			if tt.want == nil {
				require.ErrorIs(t, err, domain.ErrInvalidRelease)
				require.Nil(t, got)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestReleaseReminderAt(t *testing.T) {
	tests := []struct {
		date string
		days int
		want string
	}{
		{"2026-12-20", 0, "2026-12-20T09:00:00+03:00"},
		{"2026-12-20", 1, "2026-12-19T09:00:00+03:00"},
		{"2026-12-20", 3, "2026-12-17T09:00:00+03:00"},
		{"2026-12-20", 7, "2026-12-13T09:00:00+03:00"},
		{"2026-12-20", 30, "2026-11-20T09:00:00+03:00"},
		{"2027-01-03", 7, "2026-12-27T09:00:00+03:00"},
		{"2028-03-01", 1, "2028-02-29T09:00:00+03:00"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			date, err := time.Parse(time.DateOnly, tt.date)
			require.NoError(t, err)
			got, err := domain.ReleaseReminderAt(date, tt.days)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.Format(time.RFC3339))
			require.Equal(t, "Europe/Moscow", got.Location().String())
		})
	}

	for _, days := range []int{-1, 31} {
		got, err := domain.ReleaseReminderAt(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), days)
		require.ErrorIs(t, err, domain.ErrInvalidRelease)
		require.True(t, got.IsZero())
	}

	got, err := domain.ReleaseReminderAt(time.Time{}, 7)
	require.ErrorIs(t, err, domain.ErrInvalidRelease)
	require.True(t, got.IsZero())
}

func TestLatestDueReminder(t *testing.T) {
	premiere := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		days  []int
		now   string
		want  int
		found bool
	}{
		{"before first threshold", []int{7, 3}, "2026-12-13T08:59:59+03:00", 0, false},
		{"exact threshold", []int{7, 3}, "2026-12-13T09:00:00+03:00", 7, true},
		{"late subscription", []int{7, 3}, "2026-12-18T12:00:00+03:00", 3, true},
		{"order does not matter", []int{3, 7}, "2026-12-18T12:00:00+03:00", 3, true},
		{"zero is a valid result", []int{7, 0, 3}, "2026-12-20T09:00:00+03:00", 0, true},
		{"defaults", nil, "2026-12-18T12:00:00+03:00", 3, true},
		{"last second of premiere day", []int{0}, "2026-12-20T23:59:59+03:00", 0, true},
		{"next midnight ends reminders", []int{7, 3}, "2026-12-21T00:00:00+03:00", 0, false},
		{"after premiere day", []int{7, 3}, "2026-12-25T12:00:00+03:00", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tt.now)
			require.NoError(t, err)
			day, found, err := domain.LatestDueReminder(premiere, tt.days, now)
			require.NoError(t, err)
			require.Equal(t, tt.want, day)
			require.Equal(t, tt.found, found)
		})
	}

	for _, days := range [][]int{{}, {-1}, {31}, {3, 3}} {
		_, _, err := domain.LatestDueReminder(premiere, days, premiere)
		require.ErrorIs(t, err, domain.ErrInvalidRelease)
	}

	_, _, err := domain.LatestDueReminder(time.Time{}, []int{7}, premiere)
	require.ErrorIs(t, err, domain.ErrInvalidRelease)
}
