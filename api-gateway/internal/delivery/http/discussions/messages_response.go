package discussions

import (
	"time"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
)

type messagesPage struct {
	Messages     []messageItem `json:"messages"`
	NextBeforeID *int64        `json:"next_before_id"`
}

type messageItem struct {
	ID        int64             `json:"id"`
	Author    *discussionUser   `json:"author,omitempty"`
	Text      *string           `json:"text,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	Deleted   bool              `json:"deleted"`
	ReplyTo   *replyPreview     `json:"reply_to,omitempty"`
	Reactions []reactionSummary `json:"reactions"`
}

type replyPreview struct {
	ID      int64           `json:"id"`
	Author  *discussionUser `json:"author,omitempty"`
	Text    *string         `json:"text,omitempty"`
	Deleted bool            `json:"deleted"`
}

type reactionSummary struct {
	Emoji           string `json:"emoji"`
	Count           int64  `json:"count"`
	ReactedByViewer bool   `json:"reacted_by_viewer"`
}

func toMessagesPage(response *pb.ListMessagesResponse) messagesPage {
	page := messagesPage{
		Messages:     make([]messageItem, 0, len(response.GetMessages())),
		NextBeforeID: response.NextBeforeId,
	}
	for _, message := range response.GetMessages() {
		item := messageItem{
			ID:        message.GetId(),
			Author:    toMessageAuthor(message.GetAuthor()),
			Text:      message.Text,
			CreatedAt: message.GetCreatedAt().AsTime(),
			Deleted:   message.GetDeleted(),
			Reactions: make([]reactionSummary, 0, len(message.GetReactions())),
		}
		if reply := message.GetReplyTo(); reply != nil {
			item.ReplyTo = &replyPreview{
				ID:      reply.GetId(),
				Author:  toMessageAuthor(reply.GetAuthor()),
				Text:    reply.Text,
				Deleted: reply.GetDeleted(),
			}
		}
		for _, reaction := range message.GetReactions() {
			item.Reactions = append(item.Reactions, reactionSummary{
				Emoji:           reaction.GetEmoji(),
				Count:           reaction.GetCount(),
				ReactedByViewer: reaction.GetReactedByViewer(),
			})
		}
		page.Messages = append(page.Messages, item)
	}
	return page
}

func toMessageAuthor(author *pb.DiscussionCreator) *discussionUser {
	if author == nil {
		return nil
	}
	return &discussionUser{
		ID:             author.GetId(),
		Username:       author.GetUsername(),
		AvatarFilename: author.AvatarFilename,
	}
}
