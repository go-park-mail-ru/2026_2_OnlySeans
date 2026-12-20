//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	pg "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository/postgres"
	uc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
	"time"
)

func TestProfilePrivacyPostgresScenario(t *testing.T) {
	dsn := os.Getenv("PROFILE_PRIVACY_TEST_DSN")
	if dsn == "" {
		t.Skip("PROFILE_PRIVACY_TEST_DSN is required")
	}
	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	suffix := fmt.Sprint(time.Now().UnixNano())
	var owner, viewer int64
	for i, target := range []*int64{&owner, &viewer} {
		name := fmt.Sprintf("privacy_%d_%s", i, suffix)
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO account(role_id,email,username,password_hash) SELECT id,$1,$2,$3 FROM role ORDER BY id LIMIT 1 RETURNING id`, name+"@example.test", name, strings.Repeat("x", 60)).Scan(target))
	}
	filmIDs := []int64{}
	t.Cleanup(func() {
		for _, id := range filmIDs {
			_, cleanupErr := db.Exec(`DELETE FROM film WHERE id=$1`, id)
			require.NoError(t, cleanupErr)
		}
		_, cleanupErr := db.Exec(`DELETE FROM account_role_history WHERE account_id IN ($1,$2)`, owner, viewer)
		require.NoError(t, cleanupErr)
		_, cleanupErr = db.Exec(`DELETE FROM account WHERE id IN ($1,$2)`, owner, viewer)
		require.NoError(t, cleanupErr)
	})
	for i := 0; i < 2; i++ {
		var film int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO film(title,film_type,production_year,age_limit) VALUES($1,'movie',2026,16) RETURNING id`, fmt.Sprintf("Privacy film %d", i)).Scan(&film))
		filmIDs = append(filmIDs, film)
		_, err = db.ExecContext(ctx, `INSERT INTO film_rating(account_id,film_id,score) VALUES($1,$2,8)`, owner, film)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `INSERT INTO film_rating(account_id,film_id,score) VALUES($1,$2,2)`, viewer, film)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `INSERT INTO review(account_id,film_id,title,content) VALUES($1,$2,'Test review',$3)`, owner, film, strings.Repeat("review ", 10))
		require.NoError(t, err)
	}
	for _, kind := range []string{"favorite", "watched", "watch_later"} {
		var folder int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO folder(account_id,title,folder_type) VALUES($1,$2,$2) RETURNING id`, owner, kind).Scan(&folder))
		for _, film := range filmIDs {
			_, err = db.ExecContext(ctx, `INSERT INTO folder_item(folder_id,film_id) VALUES($1,$2)`, folder, film)
			require.NoError(t, err)
		}
	}
	repo := pg.NewProfileRepo(db, nil)
	log := testutil.DiscardLogger()
	identityCase := uc.NewGetProfileIdentityUseCase(repo, log, metrics.New())
	sectionCase := uc.NewGetProfileSectionUseCase(repo, log, metrics.New())
	privacyCase := uc.NewSetProfilePrivacyUseCase(repo, log, metrics.New())
	identity, err := identityCase.GetProfileIdentity(ctx, viewer, owner)
	require.NoError(t, err)
	require.False(t, identity.IsPrivate)
	for _, section := range []string{"reviews", "ratings", "favorites", "watched", "watch-later"} {
		first, err := sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: section, Limit: 1, Offset: 0})
		require.NoError(t, err)
		require.EqualValues(t, 2, first.Total)
		require.Len(t, first.Entries, 1)
		require.NotNil(t, first.Entries[0].Film.Score)
		require.EqualValues(t, 8, *first.Entries[0].Film.Score)
		require.EqualValues(t, 5, first.Entries[0].Film.Average)
		second, err := sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: section, Limit: 1, Offset: 1})
		require.NoError(t, err)
		require.Len(t, second.Entries, 1)
		require.NotEqual(t, first.Entries[0].Film.ID, second.Entries[0].Film.ID)
		last, err := sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: section, Limit: 1, Offset: 2})
		require.NoError(t, err)
		require.Empty(t, last.Entries)
		require.EqualValues(t, 2, last.Total)
	}
	require.NoError(t, privacyCase.SetProfilePrivacy(ctx, owner, true))
	identity, err = identityCase.GetProfileIdentity(ctx, viewer, owner)
	require.NoError(t, err)
	require.True(t, identity.IsPrivate)
	for _, section := range []string{"reviews", "ratings", "favorites", "watched", "watch-later"} {
		_, err = sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: section, Limit: 20, Offset: 0})
		require.ErrorIs(t, err, domain.ErrProfileClosed)
		own, err := sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: owner, OwnerID: owner, Section: section, Limit: 20, Offset: 0})
		require.NoError(t, err)
		require.EqualValues(t, 2, own.Total)
		_, err = repo.ProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: section, Limit: 20, Offset: 0})
		require.ErrorIs(t, err, domain.ErrProfileClosed)
	}
	require.NoError(t, privacyCase.SetProfilePrivacy(ctx, owner, false))
	_, err = sectionCase.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: viewer, OwnerID: owner, Section: "reviews", Limit: 20, Offset: 0})
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE account SET deleted_at=now() WHERE id=$1`, owner)
	require.NoError(t, err)
	_, err = identityCase.GetProfileIdentity(ctx, viewer, owner)
	require.ErrorIs(t, err, domain.ErrUserNotFound)
}
