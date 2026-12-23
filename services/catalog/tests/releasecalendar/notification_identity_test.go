package releasecalendar_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNotificationReminderIdentityPreservesLegacyRows(t *testing.T) {
	db := cleanupDB(t)
	var id int64
	require.NoError(t, db.QueryRow(`INSERT INTO notification(account_id,film_id,message,notification_type)
		VALUES(1,2,'Legacy reminder','release_reminder') RETURNING id`).Scan(&id))
	var revision, days sql.NullInt64
	require.NoError(t, db.QueryRow(`SELECT release_revision,remind_before_days FROM notification WHERE id=$1`, id).
		Scan(&revision, &days))
	require.False(t, revision.Valid)
	require.False(t, days.Valid)

	for _, invalid := range []struct {
		revision any
		days     any
	}{{nil, 3}, {0, nil}, {-1, 3}, {0, -1}, {0, 31}} {
		_, err := db.Exec(`UPDATE notification SET release_revision=$1,remind_before_days=$2 WHERE id=$3`,
			invalid.revision, invalid.days, id)
		require.ErrorContains(t, err, "SQLSTATE 23514")
	}

	for _, day := range []int{0, 30} {
		execCleanup(t, db, `UPDATE notification SET release_revision=2,remind_before_days=$1 WHERE id=$2`, day, id)
	}

	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=34`)
	runUpgrade(t, db)
	require.NoError(t, db.QueryRow(`SELECT release_revision,remind_before_days FROM notification WHERE id=$1`, id).
		Scan(&revision, &days))
	require.EqualValues(t, 2, revision.Int64)
	require.EqualValues(t, 30, days.Int64)
	runCatalogMigrations(t, db, "000035_reminder_delivery.down.sql", "000034_notification_reminder_identity.down.sql", "000034_notification_reminder_identity.up.sql", "000035_reminder_delivery.up.sql")
	var message string
	require.NoError(t, db.QueryRow(`SELECT message FROM notification WHERE id=$1`, id).Scan(&message))
	require.Equal(t, "Legacy reminder", message)
}
