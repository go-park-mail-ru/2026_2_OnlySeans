package redis_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/config"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/redis"
)

func TestRedisPasswordFileSupportsURLSpecialCharacters(t *testing.T) {
	address := os.Getenv("AUTH_REDIS_TEST_URL")
	if address == "" {
		t.Skip("set AUTH_REDIS_TEST_URL")
	}

	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.NotNil(t, parsed.User)
	password, _ := parsed.User.Password()
	username := parsed.User.Username()
	parsed.User = nil

	file := filepath.Join(t.TempDir(), "password")
	for _, ending := range []struct {
		name  string
		value string
	}{
		{
			name:  "no newline",
			value: "",
		},
		{
			name:  "LF",
			value: "\n",
		},
		{
			name:  "CRLF",
			value: "\r\n",
		},
		{
			name:  "multiple LF",
			value: "\n\n",
		},
		{
			name:  "CRLF followed by LF",
			value: "\r\n\n",
		},
	} {
		t.Run(ending.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(file, []byte(password+ending.value), 0600))
			client, clientErr := redis.NewClientWithPing(t.Context(), config.RedisConfig{
				URL:          parsed.String(),
				Username:     username,
				PasswordFile: file,
			})
			require.NoError(t, clientErr)
			client.Close()
		})
	}

	parsed.User = url.User(username)
	client, err := redis.NewClientWithPing(t.Context(), config.RedisConfig{
		URL:          parsed.String(),
		PasswordFile: file,
	})
	require.NoError(t, err)
	client.Close()

	parsed.User = url.User("wrong-user")
	client, err = redis.NewClientWithPing(t.Context(), config.RedisConfig{
		URL:          parsed.String(),
		Username:     username,
		PasswordFile: file,
	})
	require.NoError(t, err)
	client.Close()
}
func TestInvalidRedisURLDoesNotExposeCredentials(t *testing.T) {
	_, err := redis.NewClientWithPing(t.Context(), config.RedisConfig{URL: "redis://user:private-secret/invalid%zz"})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "private-secret")
}
