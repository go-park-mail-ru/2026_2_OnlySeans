package webpush

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func validConfig(t *testing.T) Config {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return Config{
		Enabled:    true,
		PrivateKey: base64.RawURLEncoding.EncodeToString(key.Bytes()),
		PublicKey:  base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Subject:    "mailto:admin@example.test",
	}
}

func TestSenderValidatesVAPIDAndEncryptsRequest(t *testing.T) {
	config := validConfig(t)
	require.NoError(t, config.Validate())
	invalid := config
	invalid.PublicKey = "bad"
	require.Error(t, invalid.Validate())
	invalid = config
	invalid.Subject = "http://example.test"
	require.Error(t, invalid.Validate())

	sender, err := New(config)
	require.NoError(t, err)
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	job := domain.PushJob{
		NotificationID: 12,
		FilmID:         2,
		Message:        "secret notification body",
		Subscription: domain.PushSubscription{
			Endpoint: "https://fcm.googleapis.com/fcm/send/test",
			P256DH:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
		},
	}
	sender.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "POST", r.Method)
		require.Equal(t, "aes128gcm", r.Header.Get("Content-Encoding"))
		require.NotEmpty(t, r.Header.Get("Authorization"))
		require.Equal(t, "60", r.Header.Get("TTL"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NotContains(t, string(body), job.Message)

		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"120"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	status, retryAfter, err := sender.Send(t.Context(), job, 60)
	require.NoError(t, err)
	require.Equal(t, 429, status)
	require.EqualValues(t, 120, retryAfter.Seconds())
}
