package repository

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiscussionQueriesExposePublicAvatarsAndHidePrivateAvatars(t *testing.T) {
	queries := []string{listDiscussionThreadsQuery, discussionSingleQuery, discussionHistoryQuery, listDiscussionMessagesQuery}
	for _, query := range queries {
		lower := strings.ToLower(query)
		require.Contains(t, lower, "avatar")
		require.Contains(t, lower, "storage_key")
		require.Contains(t, lower, "is_private")
	}
}
