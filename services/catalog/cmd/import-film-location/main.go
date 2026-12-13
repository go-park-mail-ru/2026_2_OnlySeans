package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	catalogpostgres "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var location domain.FilmLocation
	filmID := flag.Int64("film-id", 0, "ID фильма")
	kind := flag.String("kind", "", "Тип места: filming, story или both")
	latitude := flag.String("latitude", "", "Широта, если у места есть координаты")
	longitude := flag.String("longitude", "", "Долгота, если у места есть координаты")
	sortOrder := flag.Int64("sort-order", 0, "Порядок показа в списке")

	flag.StringVar(&location.Name, "name", "", "Название места")
	flag.StringVar(&location.Description, "description", "", "Описание сцены")
	flag.StringVar(&location.Address, "address", "", "Адрес места")
	flag.StringVar(&location.Category, "category", "", "Тип места: building, nature, street или set")
	flag.StringVar(&location.Country, "country", "", "Страна")
	flag.BoolVar(&location.Visitable, "visitable", false, "Место можно посетить")
	flag.Func("photo-url", "Ссылка на фото, до 20 флагов в порядке показа", func(value string) error {
		location.PhotoURLs = append(location.PhotoURLs, value)

		return nil
	})
	flag.BoolVar(&location.Published, "published", false, "Опубликовать место при добавлении")
	flag.Parse()

	if flag.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}

	if *sortOrder < 0 || *sortOrder > math.MaxInt32 {
		return errors.New("sort-order must be between 0 and 2147483647")
	}

	location.FilmID = domain.FilmID(*filmID)
	location.Kind = domain.FilmLocationKind(*kind)
	location.SortOrder = int32(*sortOrder)

	if *latitude != "" || *longitude != "" {
		lat, latErr := strconv.ParseFloat(*latitude, 64)

		lon, lonErr := strconv.ParseFloat(*longitude, 64)
		if latErr != nil || lonErr != nil {
			return errors.New("latitude and longitude must be provided together as numbers")
		}

		location.Coordinates = &domain.Coordinates{
			Latitude:  lat,
			Longitude: lon,
		}
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	db, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}

	defer func() { _ = db.Close() }()

	locations := usecase.NewFilmLocationUseCase(catalogpostgres.NewFilmLocationRepo(db))

	created, err := locations.CreateFilmLocation(ctx, location)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, created.ID)

	return err
}
