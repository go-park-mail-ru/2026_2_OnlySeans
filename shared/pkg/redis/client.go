package redis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/rueidis"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/config"
)

const (
	pingTimeout = 3 * time.Second
)

func NewClientWithPing(ctx context.Context, cfg config.RedisConfig) (rueidis.Client, error) {
	options, err := rueidis.ParseURL(cfg.URL)
	if err != nil {
		return nil, errors.New("invalid Redis URL")
	}

	if cfg.Username != "" {
		options.Username = cfg.Username
	}

	if cfg.PasswordFile != "" {
		data, readErr := os.ReadFile(cfg.PasswordFile)
		if readErr != nil {
			return nil, errors.New("cannot read Redis password file")
		}

		options.Password = strings.TrimSuffix(strings.TrimRight(string(data), "\n"), "\r")
	}

	client, err := rueidis.NewClient(options)
	if err != nil {
		return nil, errors.New("cannot connect to Redis")
	}

	var success bool

	defer func() {
		if !success {
			client.Close()
		}
	}()

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	res := client.Do(pingCtx, client.B().Ping().Build())

	resultErr := res.Error()
	if resultErr != nil {
		client.Close()
		return nil, fmt.Errorf("ping redis: %w", resultErr)
	}

	success = true

	return client, nil
}
