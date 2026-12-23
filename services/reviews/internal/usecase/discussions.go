package usecase

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
)

const imageMIMEPrefix = "image/"

type DiscussionRepository interface {
	ListThreads(context.Context, int64, int64, int64) ([][]byte, error)
	ListMessages(context.Context, domain.MessagePage) ([][]byte, error)
	Photos(context.Context, int64) ([][]byte, error)
	CreateThread(context.Context, domain.DiscussionPost) (int64, error)
	Reply(context.Context, domain.DiscussionPost) (int64, error)
	ToggleLike(context.Context, domain.DiscussionTarget) (int64, error)
	ToggleReaction(context.Context, domain.DiscussionTarget) (int64, error)
	EditMessage(context.Context, domain.DiscussionEdit) (int64, error)
	DeleteMessage(context.Context, domain.DiscussionTarget) (int64, error)
}

type Discussions struct {
	repo DiscussionRepository
}

func NewDiscussions(repo DiscussionRepository) *Discussions {
	return &Discussions{
		repo: repo,
	}
}

func (s *Discussions) ListThreads(ctx context.Context, after, filmID, viewerID int64) ([][]byte, error) {
	if after < 0 || filmID < 0 || viewerID < 0 {
		return nil, domain.ErrDiscussionInvalid
	}

	return s.repo.ListThreads(ctx, after, filmID, viewerID)
}

func (s *Discussions) ListMessages(ctx context.Context, page domain.MessagePage) ([][]byte, error) {
	const maxLimit = 100
	if page.ThreadID <= 0 || page.After < 0 || page.Before < 0 || page.MessageID < 0 ||
		page.Limit < 0 || page.Limit > maxLimit ||
		(page.After > 0 && (page.Before > 0 || page.Limit > 0)) ||
		(page.MessageID > 0 && (page.After > 0 || page.Before > 0 || page.Limit > 0)) {
		return nil, domain.ErrDiscussionInvalid
	}

	return s.repo.ListMessages(ctx, page)
}

func (s *Discussions) Photos(ctx context.Context, id int64) ([][]byte, error) {
	if id <= 0 {
		return nil, domain.ErrDiscussionInvalid
	}

	return s.repo.Photos(ctx, id)
}

func validMessageText(text string) bool {
	return utf8.RuneCountInString(text) <= domain.MaxMessageRunes && !strings.ContainsRune(text, 0)
}

func validatePost(p domain.DiscussionPost) error {
	if p.UserID <= 0 {
		return domain.ErrUnauthorized
	}

	if (p.Text == "" && len(p.Images) == 0) || !validMessageText(p.Text) || len(p.Images) > domain.MaxPhotosPerMessage {
		return domain.ErrDiscussionInvalid
	}

	total := 0
	for _, image := range p.Images {
		total += len(image)
		if total > domain.MaxPhotoTotalBytes || !strings.HasPrefix(http.DetectContentType(image), imageMIMEPrefix) {
			return domain.ErrDiscussionPhoto
		}
	}

	return nil
}

func (s *Discussions) CreateThread(ctx context.Context, p domain.DiscussionPost) (int64, error) {
	p.Topic = strings.TrimSpace(p.Topic)
	p.Text = strings.TrimSpace(p.Text)

	if p.FilmID <= 0 || p.QuoteID != 0 {
		return 0, domain.ErrDiscussionInvalid
	}

	if p.Topic == "" || utf8.RuneCountInString(p.Topic) > domain.MaxTopicRunes || strings.ContainsRune(p.Topic, 0) {
		return 0, domain.ErrDiscussionInvalid
	}

	if err := validatePost(p); err != nil {
		return 0, err
	}

	return s.repo.CreateThread(ctx, p)
}

func (s *Discussions) Reply(ctx context.Context, p domain.DiscussionPost) (int64, error) {
	p.Text = strings.TrimSpace(p.Text)
	if p.ThreadID <= 0 || p.QuoteID < 0 {
		return 0, domain.ErrDiscussionInvalid
	}

	if err := validatePost(p); err != nil {
		return 0, err
	}

	return s.repo.Reply(ctx, p)
}

func validateTarget(userID, id int64) error {
	if userID <= 0 {
		return domain.ErrUnauthorized
	}

	if id <= 0 {
		return domain.ErrDiscussionInvalid
	}

	return nil
}

func (s *Discussions) ToggleLike(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	if err := validateTarget(p.UserID, p.ID); err != nil {
		return 0, err
	}

	return s.repo.ToggleLike(ctx, p)
}

func (s *Discussions) ToggleReaction(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	if !discussion.Supports(p.Emoji) {
		return 0, domain.ErrDiscussionInvalid
	}

	if err := validateTarget(p.UserID, p.ID); err != nil {
		return 0, err
	}

	return s.repo.ToggleReaction(ctx, p)
}

func (s *Discussions) DeleteMessage(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	if err := validateTarget(p.UserID, p.ID); err != nil {
		return 0, err
	}

	return s.repo.DeleteMessage(ctx, p)
}

func (s *Discussions) EditMessage(ctx context.Context, p domain.DiscussionEdit) (int64, error) {
	if err := validateTarget(p.UserID, p.ID); err != nil {
		return 0, err
	}

	p.Text = strings.TrimSpace(p.Text)
	if !validMessageText(p.Text) {
		return 0, domain.ErrDiscussionInvalid
	}

	return s.repo.EditMessage(ctx, p)
}
