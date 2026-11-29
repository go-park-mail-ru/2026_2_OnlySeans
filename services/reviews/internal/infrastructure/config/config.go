package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	sharedconfig "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/config"
)

const (
	minGRPCPort = 1
	maxGRPCPort = 65535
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
	if err != nil || port < minGRPCPort || port > maxGRPCPort {
		return fmt.Errorf("grpc.port must be between %d and %d", minGRPCPort, maxGRPCPort)
	}

	if strings.TrimSpace(c.BackendToken) == "" {
		return errors.New("reviews backend token is required")
	}

	return nil
}

func (c *Config) Address() string {
	return net.JoinHostPort(c.GRPC.Host, c.GRPC.Port)
}
