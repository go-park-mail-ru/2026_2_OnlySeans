package config

import (
	"errors"
	"net"

	sharedconfig "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/config"
)

type Config struct {
	Logger   sharedconfig.LoggerConfig     `yaml:"logger"`
	Postgres sharedconfig.PostgresConfig   `yaml:"postgres"`
	GRPC     sharedconfig.GRPCServerConfig `yaml:"grpc"`
}

func Load() *Config {
	var cfg Config
	sharedconfig.MustLoad(&cfg)
	return &cfg
}

func (c *Config) Validate() error {
	if c.GRPC.Port == "" {
		return errors.New("grpc.port is required")
	}
	return nil
}

func (c *Config) Address() string {
	return net.JoinHostPort(c.GRPC.Host, c.GRPC.Port)
}
