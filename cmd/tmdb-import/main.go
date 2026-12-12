package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tmdb-import", flag.ContinueOnError)
	flags.Usage = func() {
		_, _ = fmt.Fprintln(flags.Output(), "Usage: tmdb-import [-film-id ID] [-dry-run] match-ids|import-keywords")
		flags.PrintDefaults()
	}
	filmID := flags.Int64("film-id", 0, "process only this local film ID")

	dryRun := flags.Bool("dry-run", false, "show results without writing to PostgreSQL")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	mode := flags.Arg(0)
	if flags.NArg() != 1 || (mode != "match-ids" && mode != "import-keywords") || *filmID < 0 {
		flags.Usage()
		return errors.New("invalid arguments")
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))

	token := strings.TrimSpace(os.Getenv("TMDB_READ_ACCESS_TOKEN"))
	if databaseURL == "" || token == "" {
		return errors.New("set DATABASE_URL and TMDB_READ_ACCESS_TOKEN")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("cannot open DATABASE_URL")
	}

	defer func() { _ = db.Close() }()

	importKeywords := mode == "import-keywords"

	films, err := loadFilms(ctx, db, *filmID, importKeywords)
	if err != nil {
		return err
	}

	client := tmdbClient{
		baseURL: "https://api.themoviedb.org/3",
		token:   token,
		http:    &http.Client{Timeout: 15 * time.Second},
	}

	var processed, skipped, failed int

	for _, film := range films {
		var detail string

		var err error
		if importKeywords {
			detail, err = importFilmKeywords(ctx, db, client, film, *dryRun)
		} else {
			detail, err = matchFilmID(ctx, db, client, film, *dryRun)
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if errors.Is(err, errTMDBAuth) {
			return err
		}

		if err != nil {
			failed++

			fmt.Fprintf(os.Stderr, "film_id=%d title=%q: %v\n", film.id, film.title, err)

			continue
		}

		if detail == "" {
			skipped++
			continue
		}

		processed++

		fmt.Printf("film_id=%d title=%q %s\n", film.id, film.title, detail)
	}

	fmt.Printf("mode=%s dry_run=%t processed=%d skipped=%d failed=%d\n", mode, *dryRun, processed, skipped, failed)

	if failed > 0 {
		return fmt.Errorf("%d films failed; rerun to retry", failed)
	}

	return nil
}

func matchFilmID(ctx context.Context, db *sql.DB, client tmdbClient, film catalogFilm, dryRun bool) (string, error) {
	ids, err := client.matchIDs(ctx, film)
	if err != nil {
		return "", err
	}

	if len(ids) != 1 {
		fmt.Fprintf(os.Stderr, "skip film_id=%d title=%q year=%d matching_tmdb_ids=%v\n", film.id, film.title, film.year, ids)
		return "", nil
	}

	if !dryRun {
		if err := saveMatch(ctx, db, film, ids[0]); err != nil {
			return "", err
		}
	}

	return fmt.Sprintf("tmdb_id=%d", ids[0]), nil
}

func importFilmKeywords(ctx context.Context, db *sql.DB, client tmdbClient, film catalogFilm, dryRun bool) (string, error) {
	keywords, err := client.keywords(ctx, film)
	if err != nil {
		return "", fmt.Errorf("tmdb_id=%d: %w", film.tmdbID.Int64, err)
	}

	if !dryRun {
		if err := saveKeywords(ctx, db, film, keywords); err != nil {
			return "", err
		}
	}

	return fmt.Sprintf("tmdb_id=%d keywords=%d", film.tmdbID.Int64, len(keywords)), nil
}
