package discussions

import (
	"time"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
)

type DiscussionID string

type discussionPage struct {
	Discussions []discussionItem `json:"discussions"`
	NextCursor  *string          `json:"next_cursor"`
}

type discussionItem struct {
	ID        DiscussionID    `json:"discussion_id"`
	Title     string          `json:"title"`
	CreatedAt time.Time       `json:"created_at"`
	FilmID    *int64          `json:"film_id"`
	Creator   *discussionUser `json:"creator"`
}

type discussionUser struct {
	ID             int64   `json:"id"`
	Username       string  `json:"username"`
	AvatarFilename *string `json:"avatar_filename,omitempty"`
}

func toPage(response *pb.ListDiscussionsResponse) discussionPage {
	page := discussionPage{
		Discussions: make([]discussionItem, 0, len(response.GetDiscussions())),
		NextCursor:  response.NextCursor,
	}
	for _, discussion := range response.GetDiscussions() {
		item := discussionItem{
			ID:        DiscussionID(discussion.GetDiscussionId()),
			Title:     discussion.GetTitle(),
			CreatedAt: discussion.GetCreatedAt().AsTime(),
			FilmID:    discussion.FilmId,
		}
		if creator := discussion.GetCreator(); creator != nil {
			item.Creator = &discussionUser{
				ID: creator.GetId(), Username: creator.GetUsername(), AvatarFilename: creator.AvatarFilename,
			}
		}
		page.Discussions = append(page.Discussions, item)
	}
	return page
}
