package testutil

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func EnsureBtreeGist(t *testing.T, db *sql.DB) {
	t.Helper()

	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)

	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(t.Context(), "SELECT pg_advisory_xact_lock(2026020001)")
	require.NoError(t, err)

	_, err = tx.ExecContext(t.Context(), "CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public")
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
}
