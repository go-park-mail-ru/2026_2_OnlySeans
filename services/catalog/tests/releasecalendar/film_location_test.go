package releasecalendar_test

import (
	"database/sql"
	"os"
	"slices"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	delivery "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

const (
	locationTestFilmTitle    = "Film location test"
	locationTestPrimaryPhoto = "https://example.test/one.jpg"
	locationTestSecondPhoto  = "https://example.test/two.jpg"
	locationTestLegacyPhoto  = "https://example.test/legacy.jpg"
)

func TestListFilmLocations(t *testing.T) {
	fixture := newFilmLocationFixture(t)

	for _, test := range []struct {
		name         string
		filmID       int64
		seed         bool
		legacyHidden bool
		global       bool
		wantVisible  bool
		wantCode     codes.Code
	}{
		{
			name:   "film without locations",
			filmID: fixture.filmID,
		},
		{
			name:     "missing film",
			filmID:   fixture.filmID + fixture.otherFilmID + 1_000_000,
			wantCode: codes.NotFound,
		},
		{
			name:        "new location appears in the film list",
			filmID:      fixture.filmID,
			seed:        true,
			wantVisible: true,
		},
		{
			name:        "new location appears on the map",
			seed:        true,
			global:      true,
			wantVisible: true,
		},
		{
			name:         "previously hidden location appears in the film list",
			filmID:       fixture.filmID,
			seed:         true,
			legacyHidden: true,
			wantVisible:  true,
		},
		{
			name:         "previously hidden location appears on the map",
			seed:         true,
			global:       true,
			legacyHidden: true,
			wantVisible:  true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var location *pb.FilmLocation

			if test.seed {
				location = fixture.createLocation(t, filmLocationTestInput())
			}

			if test.legacyHidden {
				_, err := fixture.db.ExecContext(t.Context(), "UPDATE film_location SET published = false WHERE id = $1", location.Id)
				require.NoError(t, err)
			}

			var visible []*pb.FilmLocation
			var err error

			if test.global {
				page, mapErr := fixture.client.ListMapAllLocations(t.Context(), &pb.ListMapAllLocationsRequest{})
				visible, err = page.GetLocations(), mapErr
			} else {
				page, filmErr := fixture.client.ListFilmLocations(t.Context(), &pb.ListFilmLocationsRequest{
					FilmId: test.filmID,
				})
				visible, err = page.GetLocations(), filmErr
			}

			require.Equal(t, test.wantCode, status.Code(err))

			if test.wantCode != codes.OK {
				return
			}

			if test.global {
				visible = slices.DeleteFunc(visible, func(entry *pb.FilmLocation) bool {
					return entry.FilmId != fixture.filmID
				})
			}

			if test.wantVisible {
				require.Len(t, visible, 1)
				require.True(t, proto.Equal(location, visible[0]))
			} else {
				require.Empty(t, visible)
			}
		})
	}
}

func TestCreateFilmLocation(t *testing.T) {
	fixture := newFilmLocationFixture(t)

	for _, test := range []struct {
		name      string
		longitude *float64
		wantCode  codes.Code
	}{
		{
			name:     "coordinates require longitude",
			wantCode: codes.InvalidArgument,
		},
		{
			name:      "creates a location with a legacy photo and latitude zero",
			longitude: proto.Float64(42),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := filmLocationTestInput()
			input.Coordinates.Longitude = test.longitude
			response, err := fixture.client.CreateFilmLocation(t.Context(), &pb.CreateFilmLocationRequest{
				FilmId:   fixture.filmID,
				Location: input,
			})
			require.Equal(t, test.wantCode, status.Code(err))

			if test.wantCode != codes.OK {
				return
			}

			location := response.GetLocation()
			require.NotNil(t, location)
			require.Equal(t, "Лестница", location.Name)
			require.NotNil(t, location.GetCoordinates().Latitude)
			require.Zero(t, location.GetCoordinates().GetLatitude())
			require.Equal(t, []string{locationTestLegacyPhoto}, location.Photos)
		})
	}
}

func TestFilmLocationPhotoURLByteLimit(t *testing.T) {
	fixture := newFilmLocationFixture(t)

	const prefix = "https://example.test/a"
	atLimit := prefix + strings.Repeat("я", (2048-len(prefix))/2)
	require.Len(t, atLimit, 2048)

	overLimit := atLimit + "a"
	for _, test := range []struct {
		name      string
		photoURL  *string
		photos    *pb.FilmLocationPhotos
		wantError string
	}{
		{
			name:     "single URL exactly at the byte limit",
			photoURL: proto.String(atLimit),
		},
		{
			name:      "single URL one byte over the limit",
			photoURL:  proto.String(overLimit),
			wantError: "photo_url must be an HTTP(S) URL of up to 2048 bytes",
		},
		{
			name: "gallery URL one byte over the limit",
			photos: &pb.FilmLocationPhotos{
				Urls: []string{locationTestPrimaryPhoto, overLimit},
			},
			wantError: "photos[1] must be an HTTP(S) URL of up to 2048 bytes",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := filmLocationTestInput()
			input.PhotoUrl = test.photoURL
			input.Photos = test.photos

			response, err := fixture.client.CreateFilmLocation(t.Context(), &pb.CreateFilmLocationRequest{
				FilmId:   fixture.filmID,
				Location: input,
			})
			if test.wantError != "" {
				require.Equal(t, codes.InvalidArgument, status.Code(err))
				require.ErrorContains(t, err, test.wantError)

				return
			}

			require.NoError(t, err)
			require.Equal(t, atLimit, response.GetLocation().GetPhotoUrl())
		})
	}
}

func TestUpdateFilmLocation(t *testing.T) {
	fixture := newFilmLocationFixture(t)
	update := &pb.FilmLocationInput{
		ClearCoordinates: proto.Bool(true),
		Address:          proto.String(""),
		Category:         proto.String("street"),
		Country:          proto.String("  Исландия  "),
		Visitable:        proto.Bool(true),
		Photos: &pb.FilmLocationPhotos{
			Urls: []string{locationTestPrimaryPhoto, locationTestSecondPhoto},
		},
	}

	for _, test := range []struct {
		name       string
		filmID     int64
		seedFacets bool
		input      *pb.FilmLocationInput
		want       *pb.FilmLocation
		wantCode   codes.Code
	}{
		{
			name:     "wrong film",
			filmID:   fixture.otherFilmID,
			input:    update,
			wantCode: codes.NotFound,
		},
		{
			name:   "false clear flag alone is an empty update",
			filmID: fixture.filmID,
			input: &pb.FilmLocationInput{
				ClearCoordinates: proto.Bool(false),
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name:   "rejects setting and clearing coordinates together",
			filmID: fixture.filmID,
			input: &pb.FilmLocationInput{
				ClearCoordinates: proto.Bool(true),
				Coordinates: &pb.FilmLocationCoordinates{
					Latitude:  proto.Float64(1),
					Longitude: proto.Float64(2),
				},
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name:   "updates details and photos",
			filmID: fixture.filmID,
			input:  update,
			want: &pb.FilmLocation{
				Category:  "street",
				Country:   "Исландия",
				Visitable: true,
				PhotoUrl:  locationTestPrimaryPhoto,
				Photos:    []string{locationTestPrimaryPhoto, locationTestSecondPhoto},
			},
		},
		{
			name:       "replaces the first photo only",
			filmID:     fixture.filmID,
			seedFacets: true,
			input: &pb.FilmLocationInput{
				PhotoUrl:         proto.String(locationTestPrimaryPhoto),
				ClearCoordinates: proto.Bool(false),
			},
			want: &pb.FilmLocation{
				Address:   "ул. Тестовая",
				Category:  "street",
				Visitable: true,
				Coordinates: &pb.FilmLocationCoordinates{
					Latitude:  proto.Float64(0),
					Longitude: proto.Float64(42),
				},
				PhotoUrl: locationTestPrimaryPhoto,
				Photos:   []string{locationTestPrimaryPhoto, locationTestSecondPhoto},
			},
		},
		{
			name:       "clears the first photo only",
			filmID:     fixture.filmID,
			seedFacets: true,
			input: &pb.FilmLocationInput{
				PhotoUrl: proto.String(""),
			},
			want: &pb.FilmLocation{
				Address:   "ул. Тестовая",
				Category:  "street",
				Visitable: true,
				Coordinates: &pb.FilmLocationCoordinates{
					Latitude:  proto.Float64(0),
					Longitude: proto.Float64(42),
				},
				PhotoUrl: locationTestSecondPhoto,
				Photos:   []string{locationTestSecondPhoto},
			},
		},
		{
			name:   "rejects an invalid category",
			filmID: fixture.filmID,
			input: &pb.FilmLocationInput{
				Category: proto.String("invalid"),
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name:       "explicit empty array clears all photos",
			filmID:     fixture.filmID,
			seedFacets: true,
			input: &pb.FilmLocationInput{
				Photos:    &pb.FilmLocationPhotos{},
				Visitable: proto.Bool(false),
			},
			want: &pb.FilmLocation{
				Address:  "ул. Тестовая",
				Category: "street",
				Coordinates: &pb.FilmLocationCoordinates{
					Latitude:  proto.Float64(0),
					Longitude: proto.Float64(42),
				},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := filmLocationTestInput()

			input.Photos = &pb.FilmLocationPhotos{
				Urls: []string{locationTestLegacyPhoto, locationTestSecondPhoto},
			}
			if test.seedFacets {
				input.Category = proto.String("street")
				input.Visitable = proto.Bool(true)
			}

			location := fixture.createLocation(t, input)

			response, err := fixture.client.UpdateFilmLocation(t.Context(), &pb.UpdateFilmLocationRequest{
				FilmId:     test.filmID,
				LocationId: location.Id,
				Location:   test.input,
			})
			require.Equal(t, test.wantCode, status.Code(err))

			if test.wantCode != codes.OK {
				return
			}

			want := proto.CloneOf(test.want)
			want.Id = location.Id
			want.FilmId = fixture.filmID
			want.Name = "Лестница"
			want.Kind = "both"
			want.FilmTitle = locationTestFilmTitle
			want.FilmYear = 2020
			want.FilmGenres = []string{"Map test genre"}
			updated := response.GetLocation()
			require.True(t, proto.Equal(want, updated), "want %s, got %s", want, updated)

			list, err := fixture.client.ListFilmLocations(t.Context(), &pb.ListFilmLocationsRequest{
				FilmId: fixture.filmID,
			})
			require.NoError(t, err)
			require.Len(t, list.Locations, 1)
			require.True(t, proto.Equal(want, list.Locations[0]))
		})
	}
}

func TestDeleteFilmLocation(t *testing.T) {
	fixture := newFilmLocationFixture(t)

	for _, test := range []struct {
		name      string
		filmID    int64
		wantCode  codes.Code
		wantCount int
	}{
		{
			name:      "wrong film leaves location intact",
			filmID:    fixture.otherFilmID,
			wantCode:  codes.NotFound,
			wantCount: 1,
		},
		{
			name:   "correct film deletes location",
			filmID: fixture.filmID,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			location := fixture.createLocation(t, filmLocationTestInput())
			response, err := fixture.client.DeleteFilmLocation(t.Context(), &pb.DeleteFilmLocationRequest{
				FilmId:     test.filmID,
				LocationId: location.Id,
			})
			require.Equal(t, test.wantCode, status.Code(err))

			if test.wantCode == codes.OK {
				require.NotNil(t, response.GetResult())
			}

			list, err := fixture.client.ListFilmLocations(t.Context(), &pb.ListFilmLocationsRequest{
				FilmId: fixture.filmID,
			})
			require.NoError(t, err)
			require.Len(t, list.Locations, test.wantCount)
		})
	}
}

type filmLocationFixture struct {
	db          *sql.DB
	client      pb.FilmLocationServiceClient
	filmID      int64
	otherFilmID int64
}

func newFilmLocationFixture(t *testing.T) filmLocationFixture {
	t.Helper()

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
	filmID := createFilm(locationTestFilmTitle)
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

	appLogger := testutil.DiscardLogger()
	locationsRepo, err := postgres.NewFilmLocationRepo(db, appLogger)
	require.NoError(t, err)

	server := grpc.NewServer()
	pb.RegisterFilmLocationServiceServer(server, delivery.NewFilmLocationHandler(
		usecase.NewFilmLocationUseCase(locationsRepo, appLogger),
	))

	return filmLocationFixture{
		db:          db,
		client:      pb.NewFilmLocationServiceClient(testutil.IntegrationGRPC(t, server)),
		filmID:      filmID,
		otherFilmID: otherFilmID,
	}
}

func (fixture filmLocationFixture) createLocation(t *testing.T, input *pb.FilmLocationInput) *pb.FilmLocation {
	t.Helper()

	response, err := fixture.client.CreateFilmLocation(t.Context(), &pb.CreateFilmLocationRequest{
		FilmId:   fixture.filmID,
		Location: input,
	})
	require.NoError(t, err)

	location := response.GetLocation()
	require.NotNil(t, location)
	t.Cleanup(func() {
		_, err := fixture.db.Exec(`DELETE FROM film_location WHERE id = $1`, location.Id)
		require.NoError(t, err)
	})

	return location
}

func filmLocationTestInput() *pb.FilmLocationInput {
	return &pb.FilmLocationInput{
		Name:     proto.String("  Лестница  "),
		Kind:     proto.String("both"),
		Address:  proto.String("ул. Тестовая"),
		PhotoUrl: proto.String(locationTestLegacyPhoto),
		Coordinates: &pb.FilmLocationCoordinates{
			Latitude:  proto.Float64(0),
			Longitude: proto.Float64(42),
		},
	}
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

func TestFilmLocationGallerySequence(t *testing.T) {
	fixture := newFilmLocationFixture(t)
	input := filmLocationTestInput()
	input.Photos = &pb.FilmLocationPhotos{
		Urls: []string{locationTestLegacyPhoto, locationTestPrimaryPhoto, locationTestSecondPhoto},
	}
	location := fixture.createLocation(t, input)

	for _, step := range []struct {
		url  string
		want []string
	}{
		{locationTestSecondPhoto, []string{locationTestSecondPhoto, locationTestPrimaryPhoto}},
		{"", []string{locationTestPrimaryPhoto}},
		{"", nil},
		{locationTestLegacyPhoto, []string{locationTestLegacyPhoto}},
	} {
		result, err := fixture.client.UpdateFilmLocation(t.Context(), &pb.UpdateFilmLocationRequest{
			FilmId:     fixture.filmID,
			LocationId: location.Id,
			Location: &pb.FilmLocationInput{
				PhotoUrl: proto.String(step.url),
			},
		})
		require.NoError(t, err)
		require.Equal(t, step.want, result.GetLocation().GetPhotos())

		var count int
		require.NoError(t, fixture.db.QueryRow("SELECT count(*) FROM film_location_photo WHERE film_location_id=$1", location.Id).Scan(&count))
		require.Equal(t, len(step.want), count)
	}

	input.Photos.Urls = make([]string, 21)
	for i := range input.Photos.Urls {
		input.Photos.Urls[i] = locationTestPrimaryPhoto
	}

	_, err := fixture.client.CreateFilmLocation(t.Context(), &pb.CreateFilmLocationRequest{
		FilmId:   fixture.filmID,
		Location: input,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestMapLocationPages(t *testing.T) {
	fixture := newFilmLocationFixture(t)
	_, err := fixture.db.Exec(`INSERT INTO film_location(film_id, name, kind, description)
		SELECT $1, 'Place', 'story', repeat('x', 10000) FROM generate_series(1, 1700)`, fixture.filmID)
	require.NoError(t, err)

	const limit = 50
	var lastID int64
	count := 0

	for offset := int64(0); ; offset += limit {
		page, err := fixture.client.ListMapAllLocations(t.Context(), &pb.ListMapAllLocationsRequest{
			Limit:  limit,
			Offset: offset,
		})
		require.NoError(t, err)
		require.LessOrEqual(t, len(page.Locations), limit)

		for _, location := range page.Locations {
			require.Greater(t, location.Id, lastID)
			lastID = location.Id

			if location.FilmId == fixture.filmID {
				count++
			}
		}

		if !page.HasMore {
			break
		}

		require.Len(t, page.Locations, limit)
	}

	require.Equal(t, 1700, count)
}
