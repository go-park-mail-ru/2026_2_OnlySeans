package discussions_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
)

type postRecorder struct {
	usecase.DiscussionRepository
	calls int
}

func (r *postRecorder) CreateThread(context.Context, domain.DiscussionPost) (int64, error) {
	r.calls++
	return 1, nil
}

func TestDiscussionLimits(t *testing.T) {
	repo := &postRecorder{}
	service := usecase.NewDiscussions(repo)

	photos := make([][]byte, domain.MaxPhotosPerMessage)
	for i := range photos {
		photos[i] = []byte("GIF89a")
	}

	photos[0] = make([]byte, domain.MaxPhotoTotalBytes-(len(photos)-1)*len(photos[0]))
	copy(photos[0], "GIF89a")

	post := domain.DiscussionPost{
		UserID: 1,
		FilmID: 1,
		Topic:  strings.Repeat("Я", domain.MaxTopicRunes),
		Text:   strings.Repeat("Ю", domain.MaxMessageRunes),
		Images: photos,
	}

	ctx := context.Background()
	_, err := service.CreateThread(ctx, post)
	require.NoError(t, err)

	over := post
	over.Topic += "я"
	_, err = service.CreateThread(ctx, over)
	require.ErrorIs(t, err, domain.ErrDiscussionInvalid)

	over = post
	over.Text += "ю"
	_, err = service.CreateThread(ctx, over)
	require.ErrorIs(t, err, domain.ErrDiscussionInvalid)

	over = post

	over.Images = append(photos, []byte("GIF89a"))
	_, err = service.CreateThread(ctx, over)
	require.ErrorIs(t, err, domain.ErrDiscussionInvalid)

	post.Images[0] = append(post.Images[0], 0)
	_, err = service.CreateThread(ctx, post)
	require.ErrorIs(t, err, domain.ErrDiscussionPhoto)
	require.Equal(t, 1, repo.calls)
}
