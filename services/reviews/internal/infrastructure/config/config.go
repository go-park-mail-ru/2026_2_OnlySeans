package config

import (
	"errors"
	"net"
	"strconv"
	"strings"

	sharedconfig "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/config"
)

type Config struct {
	Logger       sharedconfig.LoggerConfig     `yaml:"logger"`
	Postgres     sharedconfig.PostgresConfig   `yaml:"postgres"`
	GRPC         sharedconfig.GRPCServerConfig `yaml:"grpc"`
	BackendToken string                        `yaml:"backend_token" env:"REVIEWS_GRPC_TOKEN"`
}

func Load() *Config {
	var cfg Config
	sharedconfig.MustLoad(&cfg)

	return &cfg
}

func (c *Config) Validate() error {
	if strings.TrimSpace(c.GRPC.Host) == "" {
		return errors.New("grpc.host is required")
	}

	port, err := strconv.Atoi(c.GRPC.Port)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("grpc.port must be between 1 and 65535")
	}

	if strings.TrimSpace(c.BackendToken) == "" {
		return errors.New("reviews backend token is required")
	}

	return nil
}

func (c *Config) Address() string {
	return net.JoinHostPort(c.GRPC.Host, c.GRPC.Port)
}
