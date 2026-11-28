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
	require.NoError(t, os.WriteFile(file, []byte(password+"\n"), 0600))
	client, err := redis.NewClientWithPing(t.Context(), config.RedisConfig{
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
