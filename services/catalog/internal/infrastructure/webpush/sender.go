package webpush

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/mailru/easyjson"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

type Config struct {
	Enabled    bool   `yaml:"enabled" env:"WEB_PUSH_ENABLED"`
	PublicKey  string `yaml:"public_key" env:"VAPID_PUBLIC_KEY"`
	PrivateKey string `yaml:"private_key" env:"VAPID_PRIVATE_KEY"`
	Subject    string `yaml:"subject" env:"VAPID_SUBJECT"`
}

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}

	privateBytes, err := base64.RawURLEncoding.DecodeString(c.PrivateKey)
	if err != nil {
		return errors.New("invalid VAPID private key")
	}

	private, err := ecdh.P256().NewPrivateKey(privateBytes)
	if err != nil {
		return errors.New("invalid VAPID private key")
	}

	public, err := base64.RawURLEncoding.DecodeString(c.PublicKey)
	if err != nil || !bytes.Equal(public, private.PublicKey().Bytes()) {
		return errors.New("VAPID keys do not match")
	}

	subject, err := url.Parse(c.Subject)
	if err != nil {
		return errors.New("VAPID subject must be mailto or https")
	}

	validMailto := subject.Scheme == "mailto" && subject.Opaque != ""
	validHTTPS := subject.Scheme == "https" && subject.Hostname() != ""

	if !validMailto && !validHTTPS {
		return errors.New("VAPID subject must be mailto or https")
	}

	return nil
}

type Sender struct {
	config Config
	client *http.Client
}

func New(config Config) (*Sender, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &Sender{config: config, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{DialContext: publicDial, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConnsPerHost: 4},
	}}, nil
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}

	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	var lastError error

	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip == netip.MustParseAddr("169.254.169.254") {
			continue
		}

		conn, dialErr := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}

		lastError = dialErr
	}

	if lastError == nil {
		lastError = errors.New("push address is not public")
	}

	return nil, lastError
}

func (s *Sender) Send(ctx context.Context, job domain.PushJob, ttl int) (int, time.Duration, error) {
	if !s.config.Enabled {
		return 0, 0, errors.New("web push disabled")
	}

	if err := job.Subscription.Validate(); err != nil {
		return 0, 0, err
	}

	message := []rune(job.Message)
	if len(message) > 600 {
		message = message[:600]
	}

	tag := "release-" + strconv.FormatInt(job.FilmID, 10)
	if job.TestNotification {
		tag = "release-test-" + strconv.FormatInt(job.NotificationID, 10)
	}

	content := pushPayload{
		NotificationID: job.NotificationID,
		Title:          "OnlySeans",
		Body:           string(message),
		URL:            "/films/" + strconv.FormatInt(job.FilmID, 10),
		Tag:            tag,
		ValidUntil:     job.ValidUntil,
	}

	payload, err := easyjson.Marshal(content)
	if err != nil {
		return 0, 0, err
	}

	response, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: job.Subscription.Endpoint, Keys: webpush.Keys{P256dh: job.Subscription.P256DH, Auth: job.Subscription.Auth},
	}, &webpush.Options{
		Subscriber:      s.config.Subject,
		VAPIDPublicKey:  s.config.PublicKey,
		VAPIDPrivateKey: s.config.PrivateKey,
		TTL:             ttl,
		Topic:           tag,
		HTTPClient:      s.client,
	})
	if err != nil {
		return 0, 0, errors.New("push transport or encryption failed")
	}

	defer func() { _ = response.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))

	var retryAfter time.Duration
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 && seconds <= 86400 {
		retryAfter = time.Duration(seconds) * time.Second
	} else if date, err := http.ParseTime(response.Header.Get("Retry-After")); err == nil {
		retryAfter = time.Until(date)
		if retryAfter < 0 {
			retryAfter = 0
		}

		if retryAfter > 24*time.Hour {
			retryAfter = 24 * time.Hour
		}
	}

	return response.StatusCode, retryAfter, nil
}
