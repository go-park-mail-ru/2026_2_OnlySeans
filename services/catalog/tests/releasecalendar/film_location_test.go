package releasecalendar_test

import (
	"database/sql"
	"os"
	"slices"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	delivery "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestFilmLocationLifecycle(t *testing.T) {
	db := filmLocationTestDB(t)
	ctx := t.Context()
	createFilm := func(title string) int64 {
		var filmID int64
		err := db.QueryRowContext(ctx, `INSERT INTO film (title, film_type, production_year, age_limit)
			VALUES ($1, 'movie', 2020, 0) RETURNING id`, title).Scan(&filmID)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := db.Exec(`DELETE FROM film WHERE id = $1`, filmID)
			require.NoError(t, err)
		})

		return filmID
	}
	filmID := createFilm("Film location test")
	otherFilmID := createFilm("Other film location test")
	var genreID int64
	err := db.QueryRowContext(ctx, `INSERT INTO genre (name, slug)
		VALUES ('Map test genre', 'map-test-genre') RETURNING id`).Scan(&genreID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(`DELETE FROM genre WHERE id = $1`, genreID)
		require.NoError(t, err)
	})

	_, err = db.ExecContext(ctx, `INSERT INTO film_genre (film_id, genre_id) VALUES ($1, $2)`, filmID, genreID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(`DELETE FROM film_genre WHERE film_id = $1 AND genre_id = $2`, filmID, genreID)
		require.NoError(t, err)
	})
	const primaryPhoto = "https://example.test/one.jpg"
	const secondPhoto = "https://example.test/two.jpg"
	const legacyPhoto = "https://example.test/legacy.jpg"
	server := grpc.NewServer()
	pb.RegisterFilmLocationServiceServer(server, delivery.NewFilmLocationHandler(
		usecase.NewFilmLocationUseCase(postgres.NewFilmLocationRepo(db)),
	))
	client := pb.NewFilmLocationServiceClient(testutil.IntegrationGRPC(t, server))

	listing, err := client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{FilmId: filmID})
	require.NoError(t, err)
	require.Empty(t, listing.Locations)

	_, err = client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{FilmId: filmID + otherFilmID + 1_000_000})
	require.Equal(t, codes.NotFound, status.Code(err))

	create := &pb.CreateFilmLocationRequest{
		FilmId: filmID,
		Location: &pb.FilmLocationInput{
			Name:        proto.String("  Лестница  "),
			Kind:        proto.String("both"),
			Address:     proto.String("ул. Тестовая"),
			PhotoUrl:    proto.String(legacyPhoto),
			Coordinates: &pb.FilmLocationCoordinates{Latitude: proto.Float64(0)},
		},
	}
	_, err = client.CreateFilmLocation(ctx, create)
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	create.Location.Coordinates.Longitude = proto.Float64(42)
	draft, err := client.CreateFilmLocation(ctx, create)
	require.NoError(t, err)
	require.False(t, draft.Published)
	require.Equal(t, "Лестница", draft.Name)
	require.NotNil(t, draft.Coordinates.Latitude)
	require.Zero(t, draft.Coordinates.GetLatitude())
	require.Equal(t, []string{legacyPhoto}, draft.Photos)

	all, err := client.ListPublishedLocations(ctx, &emptypb.Empty{})
	require.NoError(t, err)

	for _, location := range all.Locations {
		require.NotEqual(t, draft.Id, location.Id)
	}

	listing, err = client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{FilmId: filmID})
	require.NoError(t, err)
	require.Empty(t, listing.Locations)
	listing, err = client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{
		FilmId:        filmID,
		IncludeDrafts: true,
	})
	require.NoError(t, err)
	require.Len(t, listing.Locations, 1)

	update := &pb.UpdateFilmLocationRequest{
		FilmId:     otherFilmID,
		LocationId: draft.Id,
		Location: &pb.FilmLocationInput{
			Published:        proto.Bool(true),
			ClearCoordinates: true,
			Address:          proto.String(""),
			Category:         proto.String("street"),
			Country:          proto.String("  Исландия  "),
			Visitable:        proto.Bool(true),
			Photos:           &pb.FilmLocationPhotos{Urls: []string{primaryPhoto, secondPhoto}},
		},
	}
	_, err = client.UpdateFilmLocation(ctx, update)
	require.Equal(t, codes.NotFound, status.Code(err))

	update.FilmId = filmID
	published, err := client.UpdateFilmLocation(ctx, update)
	require.NoError(t, err)
	require.Equal(t, draft.Name, published.Name)
	require.Equal(t, draft.Kind, published.Kind)
	require.Empty(t, published.Address)
	require.Nil(t, published.Coordinates)
	require.True(t, published.Published)
	require.Equal(t, primaryPhoto, published.PhotoUrl)
	require.Equal(t, []string{primaryPhoto, secondPhoto}, published.Photos)

	listing, err = client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{FilmId: filmID})
	require.NoError(t, err)
	require.Len(t, listing.Locations, 1)
	require.Equal(t, []string{primaryPhoto, secondPhoto}, listing.Locations[0].Photos)

	all, err = client.ListPublishedLocations(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(all.Locations, func(location *pb.FilmLocation) bool {
		return proto.Equal(location, published)
	}))
	require.Equal(t, "Film location test", published.FilmTitle)
	require.EqualValues(t, 2020, published.FilmYear)
	require.Equal(t, []string{"Map test genre"}, published.FilmGenres)
	require.Equal(t, "street", published.Category)
	require.Equal(t, "Исландия", published.Country)
	require.True(t, published.Visitable)

	update.Location = &pb.FilmLocationInput{PhotoUrl: proto.String(legacyPhoto)}
	updated, err := client.UpdateFilmLocation(ctx, update)
	require.NoError(t, err)
	require.Equal(t, []string{legacyPhoto, secondPhoto}, updated.Photos)
	require.True(t, updated.Visitable)

	update.Location = &pb.FilmLocationInput{PhotoUrl: proto.String("")}
	updated, err = client.UpdateFilmLocation(ctx, update)
	require.NoError(t, err)
	require.Equal(t, []string{secondPhoto}, updated.Photos)
	require.Equal(t, secondPhoto, updated.PhotoUrl)

	update.Location = &pb.FilmLocationInput{Category: proto.String("invalid")}
	_, err = client.UpdateFilmLocation(ctx, update)
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	update.Location = &pb.FilmLocationInput{Photos: &pb.FilmLocationPhotos{}, Visitable: proto.Bool(false)}
	updated, err = client.UpdateFilmLocation(ctx, update)
	require.NoError(t, err)
	require.Empty(t, updated.Photos)
	require.Empty(t, updated.PhotoUrl)
	require.False(t, updated.Visitable)
	require.Equal(t, "street", updated.Category)

	_, err = client.DeleteFilmLocation(ctx, &pb.DeleteFilmLocationRequest{
		FilmId:     otherFilmID,
		LocationId: draft.Id,
	})
	require.Equal(t, codes.NotFound, status.Code(err))
	_, err = client.DeleteFilmLocation(ctx, &pb.DeleteFilmLocationRequest{
		FilmId:     filmID,
		LocationId: draft.Id,
	})
	require.NoError(t, err)
	listing, err = client.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{
		FilmId:        filmID,
		IncludeDrafts: true,
	})
	require.NoError(t, err)
	require.Empty(t, listing.Locations)
}

func filmLocationTestDB(t *testing.T) *sql.DB {
	t.Helper()

	if dsn := os.Getenv("FILM_LOCATIONS_TEST_DATABASE_URL"); dsn != "" {
		db, err := sql.Open("pgx", dsn)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })

		return db
	}

	dsn := os.Getenv("RELEASE_CALENDAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set RELEASE_CALENDAR_TEST_DSN or FILM_LOCATIONS_TEST_DATABASE_URL for PostgreSQL integration")
	}

	return isolatedCalendarDatabase(t, dsn)
}
