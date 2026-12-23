package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/filecleanup"
	shareds3 "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/s3"
)

type locationConfig struct {
	ProbeEndpoint string `json:"probe_endpoint"`
	Endpoint      string `json:"endpoint"`
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	AccessKey     string `json:"access_key"`
	SecretKey     string `json:"secret_key"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	path := flag.String("config", "", "storage configuration JSON file")

	flag.Parse()

	data, err := os.ReadFile(*path)
	if err != nil {
		return errors.New("cannot read storage configuration")
	}

	configs := []locationConfig{}
	if err = json.Unmarshal(data, &configs); err != nil {
		return errors.New("invalid storage configuration")
	}

	if len(configs) == 0 {
		return errors.New("at least one storage location is required")
	}

	locations := make([]filecleanup.Location, len(configs))
	for i, cfg := range configs {
		locations[i] = filecleanup.Location{Endpoint: cfg.Endpoint, Bucket: cfg.Bucket}
	}

	if err = filecleanup.ValidateLocations(locations); err != nil {
		return err
	}

	for i, cfg := range configs {
		probeEndpoint := cfg.ProbeEndpoint
		if probeEndpoint == "" {
			probeEndpoint = cfg.Endpoint
		}

		client, clientErr := shareds3.NewS3Client(shareds3.ClientConfig{
			Endpoint:  probeEndpoint,
			Region:    cfg.Region,
			AccessKey: cfg.AccessKey,
			SecretKey: cfg.SecretKey,
		})
		if clientErr != nil {
			return errors.New("invalid storage client configuration")
		}

		locations[i].Exists = func(ctx context.Context, key string) (bool, error) {
			_, err := client.HeadObject(ctx, &s3.HeadObjectInput{
				Bucket: aws.String(cfg.Bucket),
				Key:    aws.String(key),
			})
			var missing *types.NotFound

			if errors.As(err, &missing) {
				return false, nil
			}

			return err == nil, err
		}
	}

	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("cannot open database")
	}

	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			fmt.Fprintln(os.Stderr, "close database:", closeErr)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	resolved, unresolved, err := filecleanup.ResolveLegacy(ctx, db, locations)
	fmt.Printf("resolved=%d unresolved=%d\n", resolved, unresolved)

	return err
}
