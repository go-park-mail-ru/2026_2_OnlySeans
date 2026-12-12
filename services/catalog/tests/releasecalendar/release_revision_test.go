package releasecalendar_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFilmReleaseRevisionTracksEffectivePremiere(t *testing.T) {
	db := cleanupDB(t)

	tests := []struct {
		name     string
		set      string
		revision int64
	}{
		{"set world date", "world_premiere_date=DATE '2026-12-20', russia_premiere_date=NULL", 1},
		{"same date", "world_premiere_date=DATE '2026-12-20'", 1},
		{"change region with same date", "russia_premiere_date=DATE '2026-12-20'", 2},
		{"ignored world date", "world_premiere_date=DATE '2026-12-25'", 2},
		{"postpone Russia", "russia_premiere_date=DATE '2026-12-25'", 3},
		{"return original Russia date", "russia_premiere_date=DATE '2026-12-20'", 4},
		{"fall back to world", "russia_premiere_date=NULL", 5},
		{"remove all dates", "world_premiere_date=NULL", 6},
		{"both still absent", "world_premiere_date=NULL, russia_premiere_date=NULL", 6},
		{"unrelated update", "title='Updated title'", 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			execCleanup(t, db, "UPDATE film SET "+tt.set+" WHERE id=2")
			var revision int64
			require.NoError(t, db.QueryRow("SELECT release_revision FROM film WHERE id=2").Scan(&revision))
			require.Equal(t, tt.revision, revision)
		})
	}

	_, err := db.Exec("UPDATE film SET release_revision=-1 WHERE id=2")
	require.ErrorContains(t, err, "SQLSTATE 23514")
	runCatalogMigrations(t, db, "000032_release_revision.down.sql", "000032_release_revision.up.sql")
}
