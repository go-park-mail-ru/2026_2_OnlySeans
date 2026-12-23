package discussions_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
)

func TestReconnectHistory(t *testing.T) {
	dsn := os.Getenv("DISCUSSIONS_TEST_DSN")
	if dsn == "" {
		t.Skip("set DISCUSSIONS_TEST_DSN for PostgreSQL integration")
	}

	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)

	schema := fmt.Sprintf("discussion_test_%d", time.Now().UnixNano())
	cfg.RuntimeParams["search_path"] = schema

	db := stdlib.OpenDB(*cfg)

	defer func() { require.NoError(t, db.Close()) }()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)

	require.NoError(t, err)

	defer func() { _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, err) }()

	_, err = db.ExecContext(ctx, `
 CREATE TABLE film_discussion (LIKE public.film_discussion INCLUDING ALL);
 CREATE TABLE discussion_message (LIKE public.discussion_message INCLUDING ALL);
 CREATE TABLE discussion_reaction (LIKE public.discussion_reaction INCLUDING ALL);
 CREATE TABLE discussion_photo (LIKE public.discussion_photo INCLUDING ALL);
 CREATE TABLE account(id bigint,username text,deleted_at timestamptz,avatar_file_id bigint,is_private boolean NOT NULL DEFAULT false);
 CREATE TABLE file(id bigint,storage_key text);
 INSERT INTO film_discussion (film_id) VALUES (1);`)
	require.NoError(t, err)

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Errorf("rollback: %v", err)
		}
	}()
	var pid int
	require.NoError(t, tx.QueryRowContext(ctx, "SELECT pg_backend_pid() FROM film_discussion WHERE id=1 FOR SHARE").Scan(&pid))
	var first int64
	require.NoError(t, tx.QueryRowContext(ctx, "INSERT INTO discussion_message(discussion_id,account_id,message_text) VALUES(1,1,'first') RETURNING id").Scan(&first))

	repo := repository.NewDiscussionRepo(db)
	done := make(chan error, 1)

	go func() {
		_, err := repo.Reply(ctx, domain.DiscussionPost{
			ThreadID: 1,
			UserID:   1,
			Text:     "second",
		})
		done <- err
	}()

	require.Eventually(t, func() bool {
		var waiting bool
		err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))", pid).Scan(&waiting)

		return err == nil && waiting
	}, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit())
	require.NoError(t, <-done)

	rows, err := repo.ListMessages(ctx, domain.MessagePage{
		ThreadID: 1,
		After:    first,
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Contains(t, string(rows[0]), "second")
}
