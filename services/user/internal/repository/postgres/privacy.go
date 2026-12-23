package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
)

const (
	profileIdentityQuery = `SELECT a.id, a.username, f.storage_key, a.is_private
		FROM account AS a
		LEFT JOIN file AS f ON f.id = a.avatar_file_id
		WHERE a.id = $1 AND a.deleted_at IS NULL`
	setProfilePrivacyQuery = `UPDATE account SET is_private=$2 WHERE id=$1 AND deleted_at IS NULL`
	profilePrivacyQuery    = `SELECT is_private FROM account WHERE id=$1 AND deleted_at IS NULL`
)

func (r *ProfileRepo) ProfileIdentity(ctx context.Context, id int64) (_ domain.ProfileIdentity, err error) {
	op := r.operations.Start(ctx, "postgres", "profile.identity", nil)

	defer func() { op.Finish(err) }()
	var result domain.ProfileIdentity

	err = r.db.QueryRowContext(ctx, profileIdentityQuery, id).Scan(&result.ID, &result.Username, &result.AvatarFilename, &result.IsPrivate)
	if errors.Is(err, sql.ErrNoRows) {
		return result, domain.ErrUserNotFound
	}

	return result, err
}

func (r *ProfileRepo) SetProfilePrivacy(ctx context.Context, id int64, private bool) (err error) {
	op := r.operations.Start(ctx, "postgres", "profile.set_privacy", nil)

	defer func() { op.Finish(err) }()

	result, err := r.db.ExecContext(ctx, setProfilePrivacyQuery, id, private)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return domain.ErrUserNotFound
	}

	return nil
}

func (r *ProfileRepo) ProfileSection(ctx context.Context, request domain.ProfileSectionRequest) (_ domain.ProfileSection, err error) {
	viewer, owner := request.ViewerID, request.OwnerID
	section, limit, offset := request.Section, request.Limit, request.Offset

	op := r.operations.Start(ctx, "postgres", "profile.section", nil)

	defer func() { op.Finish(err) }()

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return domain.ProfileSection{}, err
	}

	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()

	var private bool
	if err = tx.QueryRowContext(ctx, profilePrivacyQuery, owner).Scan(&private); errors.Is(err, sql.ErrNoRows) {
		return domain.ProfileSection{}, domain.ErrUserNotFound
	}

	if err != nil {
		return domain.ProfileSection{}, err
	}

	if private && viewer != owner {
		return domain.ProfileSection{}, domain.ErrProfileClosed
	}
	var from, order, extra string
	args := []any{owner}

	switch section {
	case "ratings":
		from = ` FROM film_rating rating JOIN film f ON f.id=rating.film_id WHERE rating.account_id=$1`
		order = ` ORDER BY rating.updated_at DESC, f.id DESC`
		extra = `,rating.score`
	case "reviews":
		from = ` FROM review r JOIN film f ON f.id=r.film_id LEFT JOIN film_rating rating ON rating.account_id=r.account_id AND rating.film_id=r.film_id WHERE r.account_id=$1 AND r.deleted_at IS NULL`
		order = ` ORDER BY r.created_at DESC,r.id DESC`
		extra = `,rating.score,r.id,r.title,r.content,r.contains_spoilers,r.version,r.created_at`
	default:
		folderType := map[string]string{"favorites": "favorite", "watched": "watched", "watch-later": "watch_later"}[section]
		if folderType == "" {
			return domain.ProfileSection{}, domain.ErrInvalidProfileRequest
		}

		args = append(args, folderType)
		from = ` FROM folder folder JOIN folder_item item ON item.folder_id=folder.id JOIN film f ON f.id=item.film_id WHERE folder.account_id=$1 AND folder.folder_type=$2`
		order = ` ORDER BY item.created_at DESC,f.id DESC`
		extra = `,(SELECT score FROM film_rating WHERE account_id=$1 AND film_id=f.id)`
	}

	result := domain.ProfileSection{Entries: []domain.ProfileEntry{}}
	if err = tx.QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&result.Total); err != nil {
		return result, err
	}

	query := `SELECT ` + profileFilmColumns + extra + from + order + fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit, offset)

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return result, err
	}

	defer func() { err = errors.Join(err, rows.Close()) }()

	for rows.Next() {
		var entry domain.ProfileEntry
		film := &entry.Film
		values := []any{&film.ID, &film.Title, &film.Year, &film.Type, &film.AgeLimit, &film.Genres, &film.PosterURL, &film.PosterStorageKey, &film.Average}
		var score sql.NullInt32

		values = append(values, &score)
		if section == "reviews" {
			values = append(values, &entry.ReviewID, &entry.Title, &entry.Content, &entry.ContainsSpoilers, &entry.Version, &entry.CreatedAt)
		}

		if err = rows.Scan(values...); err != nil {
			return result, err
		}

		if score.Valid {
			film.Score = &score.Int32
		}

		result.Entries = append(result.Entries, entry)
	}

	if err = rows.Err(); err != nil {
		return result, err
	}

	if err = rows.Close(); err != nil {
		return result, err
	}

	return result, tx.Commit()
}
