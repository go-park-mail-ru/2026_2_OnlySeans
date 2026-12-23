package domain

import (
	"crypto/ecdh"
	"encoding/base64"
	"net/url"
	"strings"
	"time"
)

const (
	MaxPushEndpointLength = 2048
	MaxPushAttempts       = 8
	pushAuthKeyLength     = 16
)

type PushSubscription struct {
	Endpoint string
	P256DH   string
	Auth     string
}

type PushJob struct {
	ID                    int64
	NotificationID        int64
	SubscriptionID        int64
	SubscriptionUpdatedAt time.Time
	LeaseToken            string
	Attempts              int
	FilmID                int64
	Message               string
	Subscription          PushSubscription
	ValidUntil            time.Time
	TestNotification      bool
}

func (s PushSubscription) Validate() error {
	if len(s.Endpoint) > MaxPushEndpointLength {
		return ErrInvalidRelease
	}

	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Hostname() == "" || (u.Port() != "" && u.Port() != "443") {
		return ErrInvalidRelease
	}

	host := strings.ToLower(u.Hostname())
	if host != "fcm.googleapis.com" && host != "web.push.apple.com" && host != "updates.push.services.mozilla.com" && !strings.HasSuffix(host, ".notify.windows.com") {
		return ErrInvalidRelease
	}

	auth, err := base64.RawURLEncoding.DecodeString(s.Auth)
	if err != nil || len(auth) != pushAuthKeyLength {
		return ErrInvalidRelease
	}

	publicKey, err := base64.RawURLEncoding.DecodeString(s.P256DH)
	if err != nil {
		return ErrInvalidRelease
	}

	if _, err = ecdh.P256().NewPublicKey(publicKey); err != nil {
		return ErrInvalidRelease
	}

	return nil
}
