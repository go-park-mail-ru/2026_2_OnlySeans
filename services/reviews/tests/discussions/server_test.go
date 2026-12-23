package discussions_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestValidation(t *testing.T) {
	s := reviewsgrpc.NewDiscussionHandler(usecase.NewDiscussions(nil), testutil.DiscardLogger())
	ctx := context.Background()

	_, err := s.CreateThread(ctx, &pb.DiscussionPost{
		FilmId: 1,
		Topic:  " ",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}

	require.Equal(t, "invalid discussion data", status.Convert(err).Message())

	_, err = s.ToggleReaction(ctx, &pb.DiscussionTarget{
		Emoji: "unknown",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}

	_, err = s.DeleteMessage(ctx, &pb.DiscussionTarget{
		Id: 1,
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
}

func TestDiscussionsPostgres(t *testing.T) {
	dsn := os.Getenv("DISCUSSIONS_TEST_DSN")
	if dsn == "" {
		t.Skip("set DISCUSSIONS_TEST_DSN for PostgreSQL integration")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxOpenConns(1)

	ctx := context.Background()

	_, err = db.Exec(`CREATE TEMP TABLE account(id bigint,username text,deleted_at timestamptz,avatar_file_id bigint,is_private boolean NOT NULL DEFAULT false);
 CREATE TEMP TABLE file(id bigint,storage_key text);
 CREATE TEMP TABLE film(id bigint,title text,production_year int);
 INSERT INTO file VALUES (1,'avatars/anna.png'),(2,'avatars/kate.png');
 INSERT INTO account (id, username, avatar_file_id, is_private) VALUES (1,'anna',1,false),(2,'kate',2,true);
 INSERT INTO film VALUES (1,'Film',2026);
 CREATE TEMP TABLE film_discussion (LIKE public.film_discussion INCLUDING ALL);
 CREATE TEMP TABLE discussion_message (LIKE public.discussion_message INCLUDING ALL);
 CREATE TEMP TABLE discussion_like (LIKE public.discussion_like INCLUDING ALL);
 CREATE TEMP TABLE discussion_reaction (LIKE public.discussion_reaction INCLUDING ALL);
 CREATE TEMP TABLE discussion_photo (LIKE public.discussion_photo INCLUDING ALL);
 SET search_path=pg_temp;`)
	if err != nil {
		t.Fatal(err)
	}

	check := func(err error, code codes.Code) {
		t.Helper()

		if status.Code(err) != code {
			t.Fatalf("expected %v, got %v", code, err)
		}
	}
	s := reviewsgrpc.NewDiscussionHandler(usecase.NewDiscussions(repository.NewDiscussionRepo(db)), testutil.DiscardLogger())
	post := &pb.DiscussionPost{
		UserId: 1,
		FilmId: 1,
		Topic:  "Final",
	}
	_, err = s.CreateThread(ctx, post)
	check(err, codes.InvalidArgument)

	post.Text = "First"
	thread, err := s.CreateThread(ctx, post)
	check(err, codes.OK)
	other, err := s.CreateThread(ctx, post)
	check(err, codes.OK)

	page := &pb.DiscussionPage{
		ThreadId: thread.Id,
		ViewerId: 2,
	}
	messages, err := s.ListMessages(ctx, page)
	check(err, codes.OK)
	var first struct {
		ID     int64  `json:"id,string"`
		Author string `json:"author"`
		Avatar string `json:"avatar"`
	}

	require.Len(t, messages.JsonRows, 1)
	require.NoError(t, json.Unmarshal(messages.JsonRows[0], &first))
	require.Equal(t, "anna", first.Author)
	require.Equal(t, "/static/avatars/anna.png", first.Avatar)
	reply := &pb.DiscussionPost{
		UserId:   2,
		ThreadId: other.Id,
		Text:     "Reply",
		QuoteId:  first.ID,
	}
	_, err = s.Reply(ctx, reply)
	check(err, codes.NotFound)

	reply.Images = [][]byte{[]byte("GIF89a")}
	reply.ThreadId = thread.Id
	posted, err := s.Reply(ctx, reply)
	check(err, codes.OK)
	latest, err := s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId: thread.Id,
		Limit:    1,
	})
	check(err, codes.OK)
	require.Len(t, latest.JsonRows, 1)
	require.Contains(t, string(latest.JsonRows[0]), "First")
	require.Contains(t, string(latest.JsonRows[0]), "Анонимный пользователь")
	require.NotContains(t, string(latest.JsonRows[0]), "kate")

	older, err := s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId: thread.Id,
		Limit:    1,
		Before:   posted.Id,
	})
	check(err, codes.OK)
	require.Equal(t, messages.JsonRows, older.JsonRows)

	single, err := s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId:  thread.Id,
		MessageId: posted.Id,
	})
	check(err, codes.OK)
	require.Equal(t, latest.JsonRows, single.JsonRows)

	missing, err := s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId:  other.Id,
		MessageId: posted.Id,
	})
	check(err, codes.OK)
	require.Empty(t, missing.JsonRows)

	_, err = s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId: thread.Id,
		Limit:    101,
	})
	check(err, codes.InvalidArgument)

	photos, err := s.Photos(ctx, &pb.DiscussionTarget{
		Id: posted.Id,
	})
	check(err, codes.OK)

	if len(photos.Images) != 1 || string(photos.Images[0]) != "GIF89a" {
		t.Fatal(photos)
	}

	like := &pb.DiscussionTarget{
		UserId: 2,
		Id:     thread.Id,
	}
	_, err = s.ToggleLike(ctx, like)
	check(err, codes.OK)
	threads, err := s.ListThreads(ctx, page)
	check(err, codes.OK)
	var summary struct {
		Liked, Participated bool
		Count               int
	}

	require.Len(t, threads.JsonRows, 2)
	require.NoError(t, json.Unmarshal(threads.JsonRows[0], &summary))
	require.True(t, summary.Liked)
	require.True(t, summary.Participated)
	require.Equal(t, 2, summary.Count)

	_, err = s.ToggleLike(ctx, like)
	check(err, codes.OK)

	target := &pb.DiscussionTarget{
		UserId: 2,
		Id:     first.ID,
	}

	emojis := discussion.Emojis()
	for _, emoji := range emojis[:discussion.ReactionLimit] {
		target.Emoji = emoji
		_, err = s.ToggleReaction(ctx, target)
		check(err, codes.OK)
	}

	target.Emoji = emojis[discussion.ReactionLimit]
	_, err = s.ToggleReaction(ctx, target)
	check(err, codes.FailedPrecondition)
	require.Equal(t, "message reaction limit reached", status.Convert(err).Message())

	target.Emoji = emojis[0]
	_, err = s.ToggleReaction(ctx, target)
	check(err, codes.OK)
	_, err = s.DeleteMessage(ctx, target)
	check(err, codes.PermissionDenied)

	edit := &pb.DiscussionEdit{
		Id:     first.ID,
		UserId: 2,
		Text:   "New",
	}
	_, err = s.EditMessage(ctx, edit)
	check(err, codes.PermissionDenied)
	require.Equal(t, "message author required", status.Convert(err).Message())

	edit.UserId = 1
	edit.Text = "  "
	_, err = s.EditMessage(ctx, edit)
	check(err, codes.InvalidArgument)

	edit.Text = " New "
	_, err = s.EditMessage(ctx, edit)
	check(err, codes.OK)
	messages, err = s.ListMessages(ctx, page)
	check(err, codes.OK)
	var changed struct {
		Text  string
		Votes []any
	}

	require.Len(t, messages.JsonRows, 2)
	require.NoError(t, json.Unmarshal(messages.JsonRows[0], &changed))
	require.Equal(t, "New", changed.Text)
	require.Len(t, changed.Votes, discussion.ReactionLimit-1)

	target.UserId = 1
	_, err = s.DeleteMessage(ctx, target)
	check(err, codes.OK)
	_, err = s.EditMessage(ctx, edit)
	check(err, codes.NotFound)
	_, err = s.ToggleReaction(ctx, target)
	check(err, codes.NotFound)
	messages, err = s.ListMessages(ctx, page)
	check(err, codes.OK)

	if len(messages.JsonRows) != 1 {
		t.Fatal(messages)
	}
}
