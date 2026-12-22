package repository

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
)

const discussionPageSize = 100

func (s *DiscussionRepo) ListThreads(ctx context.Context, after, filmID, viewerID int64) ([][]byte, error) {
	return s.readDiscussionRows(ctx, listDiscussionThreadsQuery, after, filmID, viewerID, discussionPageSize)
}

func (s *DiscussionRepo) ListMessages(ctx context.Context, page domain.MessagePage) ([][]byte, error) {
	if page.MessageID > 0 {
		return s.readDiscussionRows(ctx, discussionSingleQuery, page.MessageID, page.ThreadID)
	}

	if page.Limit == 0 && page.Before == 0 {
		return s.readDiscussionRows(ctx, listDiscussionMessagesQuery, page.After, page.ThreadID, discussionPageSize)
	}

	if page.Limit == 0 {
		page.Limit = discussionPageSize
	}

	rows, err := s.readDiscussionRows(ctx, discussionHistoryQuery, page.ThreadID, page.Before, page.Limit)
	slices.Reverse(rows)

	return rows, err
}

func (s *DiscussionRepo) Photos(ctx context.Context, id int64) ([][]byte, error) {
	images, err := s.readDiscussionRows(ctx, listDiscussionPhotosQuery, id)
	if err != nil {
		return nil, err
	}

	if len(images) == 0 {
		return nil, domain.ErrDiscussionMissing
	}

	return images, nil
}

func (s *DiscussionRepo) readDiscussionRows(ctx context.Context, query string, args ...any) (data [][]byte, err error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query discussions: %w", err)
	}
	defer pgutil.CloseRows(rows, &err)

	for rows.Next() {
		var row []byte
		if err := rows.Scan(&row); err != nil {
			return nil, fmt.Errorf("scan discussion row: %w", err)
		}

		data = append(data, row)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate discussion rows: %w", err)
	}

	return data, nil
}
