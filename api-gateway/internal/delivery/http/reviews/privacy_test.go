package reviews

import (
	"testing"

	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/stretchr/testify/require"
)

func TestToReviewDTOMarksPrivateAuthor(t *testing.T) {
	private := toReviewDTO(&reviewspb.Review{AuthorId: 0, AuthorUsername: "Анонимный пользователь"})
	require.True(t, private.AuthorIsPrivate)
	require.Zero(t, private.AuthorID)
	require.Equal(t, "Анонимный пользователь", private.AuthorUsername)

	public := toReviewDTO(&reviewspb.Review{AuthorId: 7, AuthorUsername: "anna"})
	require.False(t, public.AuthorIsPrivate)
	require.Equal(t, int64(7), public.AuthorID)
}
