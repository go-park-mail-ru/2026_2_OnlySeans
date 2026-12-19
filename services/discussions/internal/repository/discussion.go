package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

type Repository struct {
	db        *sql.DB
	appLogger logger.Logger
}

func New(db *sql.DB, appLogger logger.Logger) *Repository {
	return &Repository{db: db, appLogger: appLogger}
}

func (r *Repository) FilmExists(ctx context.Context, id domain.FilmID) (_ bool, operationErr error) {
	operation := storage.StartOperation(ctx, r.appLogger, "postgres", "discussion.film_exists", map[string]any{"film_id": id})
	defer func() { operation.Finish(operationErr) }()

	operation.Stage = "query"
	var exists bool
	err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM film WHERE id = $1)", int64(id)).Scan(&exists)
	return exists, err
}

func (r *Repository) List(ctx context.Context, filmID *domain.FilmID, after *domain.ListPosition, limit int) (_ []domain.ListEntry, operationErr error) {
	fields := map[string]any{"limit": limit, "has_cursor": after != nil}
	if filmID != nil {
		fields["film_id"] = *filmID
	}
	operation := storage.StartOperation(ctx, r.appLogger, "postgres", "discussion.list", fields)
	defer func() { operation.Finish(operationErr) }()

	query := `SELECT d.id, d.topic_id::text, d.title, d.created_at, d.film_id,
	                 a.id, COALESCE(a.username, ''), f.storage_key
	          FROM film_discussion AS d
	          LEFT JOIN account AS a ON a.id = d.creator_id AND a.deleted_at IS NULL
	          LEFT JOIN file AS f ON f.id = a.avatar_file_id`
	var conditions []string
	var args []any
	if filmID != nil {
		args = append(args, int64(*filmID))
		conditions = append(conditions, "d.film_id = $1")
	}
	if after != nil {
		conditions = append(conditions, fmt.Sprintf("(d.created_at, d.id) < ($%d, $%d)", len(args)+1, len(args)+2))
		args = append(args, after.CreatedAt, after.RowID)
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	args = append(args, limit)
	query += fmt.Sprintf(" ORDER BY d.created_at DESC, d.id DESC LIMIT $%d", len(args))
	operation.Stage = "query"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query discussions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	operation.Stage = "scan"
	entries := make([]domain.ListEntry, 0, limit)
	for rows.Next() {
		var entry domain.ListEntry
		discussion := &entry.Discussion
		var creatorID *domain.UserID
		var username string
		var avatar *string
		if err := rows.Scan(&entry.Position.RowID, &discussion.ID, &discussion.Title, &discussion.CreatedAt,
			&discussion.FilmID, &creatorID, &username, &avatar); err != nil {
			return nil, fmt.Errorf("scan discussion: %w", err)
		}
		entry.Position.CreatedAt = discussion.CreatedAt
		if creatorID != nil {
			discussion.Creator = &domain.Creator{ID: *creatorID, Username: username}
			if avatar != nil {
				filename := strings.TrimPrefix(*avatar, "avatars/")
				discussion.Creator.AvatarFilename = &filename
			}
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
