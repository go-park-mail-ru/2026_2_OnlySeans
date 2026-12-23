package releasecalendar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func TestReminderCandidatesGroupDaysAndPageSubscriptions(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `UPDATE film SET world_premiere_date=NULL, russia_premiere_date=NULL WHERE id IN (1,2)`)
	execCleanup(t, db, `INSERT INTO release_subscription(account_id,film_id) VALUES(1,1),(1,2)`)
	execCleanup(t, db, `INSERT INTO release_subscription_reminder VALUES(1,1,7),(1,1,3),(1,2,0),(1,2,30)`)
	repo := postgres.NewReleaseRepo(db, nil)

	first, err := repo.ListReminderCandidates(t.Context(), 1, 0)
	require.NoError(t, err)
	require.Len(t, first, 1)
	require.EqualValues(t, 1, first[0].AccountID)
	require.EqualValues(t, 1, first[0].FilmID)
	require.Equal(t, "Cleanup fixture", first[0].Title)
	require.Equal(t, []int{3, 7}, first[0].RemindBeforeDays)
	require.Nil(t, first[0].WorldPremiereDate)
	require.Nil(t, first[0].RussiaPremiereDate)

	second, err := repo.ListReminderCandidates(t.Context(), 1, 1)
	require.NoError(t, err)
	require.Len(t, second, 1)
	require.EqualValues(t, 2, second[0].FilmID)
	require.Equal(t, []int{0, 30}, second[0].RemindBeforeDays)

	all, err := repo.ListReminderCandidates(t.Context(), 2, 0)
	require.NoError(t, err)
	require.Equal(t, append(first, second...), all)

	empty, err := repo.ListReminderCandidates(t.Context(), 1, 2)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)

	execCleanup(t, db, `UPDATE film SET world_premiere_date=DATE '2026-12-20' WHERE id=2`)
	updated, err := repo.ListReminderCandidates(t.Context(), 1, 1)
	require.NoError(t, err)
	require.Len(t, updated, 1)
	require.EqualValues(t, 1, updated[0].ReleaseRevision)
	require.NotNil(t, updated[0].WorldPremiereDate)
	require.Equal(t, "2026-12-20", updated[0].WorldPremiereDate.Format("2006-01-02"))
	require.Equal(t, []int{0, 30}, updated[0].RemindBeforeDays)
}
