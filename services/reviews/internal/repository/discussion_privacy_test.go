package repository

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiscussionQueriesDoNotExposeAvatarURLs(t *testing.T) {
	queries := []string{listDiscussionThreadsQuery, discussionSingleQuery, discussionHistoryQuery, listDiscussionMessagesQuery}
	for _, query := range queries {
		require.NotContains(t, strings.ToLower(query), "avatar")
		require.NotContains(t, strings.ToLower(query), "storage_key")
	}
}
