package domain_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

func TestPushSubscriptionValidation(t *testing.T) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	valid := domain.PushSubscription{Endpoint: "https://fcm.googleapis.com/fcm/send/token", P256DH: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16))}
	require.NoError(t, valid.Validate())

	for _, endpoint := range []string{"http://fcm.googleapis.com/test", "https://127.0.0.1/test", "https://localhost/test", "https://fcm.googleapis.com.evil.test/token", "https://user:password@fcm.googleapis.com/test", "https://fcm.googleapis.com:8443/test", "https://fcm.googleapis.com/test#fragment", "https://example.test/test"} {
		input := valid
		input.Endpoint = endpoint
		require.ErrorIs(t, input.Validate(), domain.ErrInvalidRelease, endpoint)
	}

	for _, endpoint := range []string{"https://updates.push.services.mozilla.com/wpush/v2/token", "https://web.push.apple.com/token", "https://wns2.notify.windows.com/token"} {
		input := valid
		input.Endpoint = endpoint
		require.NoError(t, input.Validate())
	}

	input := valid
	input.P256DH = base64.RawURLEncoding.EncodeToString(make([]byte, 65))
	require.ErrorIs(t, input.Validate(), domain.ErrInvalidRelease)
	input = valid
	input.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 15))
	require.ErrorIs(t, input.Validate(), domain.ErrInvalidRelease)
}
