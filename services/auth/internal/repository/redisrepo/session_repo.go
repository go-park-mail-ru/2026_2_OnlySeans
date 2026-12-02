package redisrepo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
	"github.com/google/uuid"
	"github.com/redis/rueidis"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessionpolicy"
)

const (
	sessionKeyPrefix   = "session:"
	refreshMaxAttempts = 8
)

const (
	sessionBackendField   = "backend"
	sessionBackendName    = "redis"
	sessionOperationField = "operation"
	sessionDurationField  = "duration_ms"
	sessionOutcomeField   = "outcome"
	sessionOutcomeOK      = "ok"
)

type sessionDTO struct {
	ID              uuid.UUID        `json:"id"`
	UserID          domain.UserID    `json:"user_id"`
	Role            accountrole.Role `json:"role"`
	ExpiresAt       time.Time        `json:"expires_at"`
	LastRefreshedAt time.Time        `json:"last_refreshed_at"`
}

// effectiveExpiry also bounds sessions created before a reduction in the configured TTL.
func (session sessionDTO) effectiveExpiry(ttl time.Duration) time.Time {
	if !session.LastRefreshedAt.IsZero() {
		limit := session.LastRefreshedAt.Add(ttl)
		if limit.Before(session.ExpiresAt) {
			return limit
		}
	}
	return session.ExpiresAt
}

type RedisSessionStore struct {
	ttl        time.Duration
	appLogger  logger.Logger
	client     rueidis.Client
	operations storage.OperationRecorder
}

func NewRedisSessionStore(
	client rueidis.Client,
	ttl time.Duration,
	appLogger logger.Logger,
	observers ...storage.ExternalObserver,
) *RedisSessionStore {
	return &RedisSessionStore{
		ttl:        ttl,
		appLogger:  appLogger,
		client:     client,
		operations: storage.NewOperationRecorder(nil, observers...),
	}
}

func sessionKey(id uuid.UUID) string {
	return sessionKeyPrefix + id.String()
}

func (s *RedisSessionStore) Create(ctx context.Context, session domain.Session) (operationErr error) {
	started := time.Now()
	defer func() {
		s.logOperation(ctx, "session.create", started, operationErr)
	}()

	remaining := time.Until(session.ExpiresAt)
	if remaining <= 0 {
		return domain.ErrSessionNotFound
	}

	data, err := json.Marshal(sessionDTO{
		ID:              session.ID,
		UserID:          session.UserID,
		Role:            session.Role,
		ExpiresAt:       session.ExpiresAt,
		LastRefreshedAt: session.LastRefreshedAt,
	})
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}

	cmd := s.client.B().
		Set().
		Key(sessionKey(session.ID)).
		Value(string(data)).
		ExSeconds(int64(math.Ceil(remaining.Seconds()))).
		Build()

	operation := s.operations.Start(ctx, "redis", "session.create", nil)
	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrSessionNotFound)
		operation.Finish(operationErr)
	}()
	res := s.client.Do(ctx, cmd)
	if res.Error() != nil {
		return fmt.Errorf("create session: %w", res.Error())
	}

	return nil
}

func (s *RedisSessionStore) Get(ctx context.Context, sessionID uuid.UUID) (_ *domain.Session, operationErr error) {
	started := time.Now()
	defer func() {
		s.logOperation(ctx, "session.get", started, operationErr)
	}()

	cmd := s.client.B().
		Get().
		Key(sessionKey(sessionID)).
		Build()

	operation := s.operations.Start(ctx, "redis", "session.get", nil)
	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrSessionNotFound)
		operation.Finish(operationErr)
	}()
	rawSession, err := s.client.Do(ctx, cmd).ToString()
	if err != nil {
		if rueidis.IsRedisNil(err) {
			return nil, domain.ErrSessionNotFound
		}

		return nil, fmt.Errorf("get session: %w", err)
	}

	var session sessionDTO
	if err := json.Unmarshal([]byte(rawSession), &session); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}

	session.ExpiresAt = session.effectiveExpiry(s.ttl)
	if !session.ExpiresAt.After(time.Now()) {
		return nil, domain.ErrSessionNotFound
	}

	return &domain.Session{
		ID:              session.ID,
		UserID:          session.UserID,
		Role:            session.Role,
		ExpiresAt:       session.ExpiresAt,
		LastRefreshedAt: session.LastRefreshedAt,
	}, nil
}

func (s *RedisSessionStore) Delete(ctx context.Context, sessionID uuid.UUID) (operationErr error) {
	started := time.Now()
	defer func() {
		s.logOperation(ctx, "session.delete", started, operationErr)
	}()

	cmd := s.client.B().
		Del().
		Key(sessionKey(sessionID)).
		Build()

	operation := s.operations.Start(ctx, "redis", "session.delete", nil)
	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrSessionNotFound)
		operation.Finish(operationErr)
	}()
	err := s.client.Do(ctx, cmd).Error()
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}

func (s *RedisSessionStore) logOperation(ctx context.Context, operation string, started time.Time, err error) {
	if s.appLogger == nil {
		return
	}

	fields := map[string]any{
		sessionBackendField:   sessionBackendName,
		sessionOperationField: operation,
		sessionDurationField:  time.Since(started).Milliseconds(),
	}

	if errors.Is(err, domain.ErrSessionNotFound) {
		fields[sessionOutcomeField] = "not_found"
		s.appLogger.InfoContext(ctx, "session operation completed", fields)

		return
	}

	if err != nil {
		fields[sessionOutcomeField] = "error"
		fields["error"] = err.Error()
		s.appLogger.ErrorContext(ctx, "session operation failed", fields)

		return
	}

	fields[sessionOutcomeField] = sessionOutcomeOK
	s.appLogger.InfoContext(ctx, "session operation completed", fields)
}

// Refresh продлевает сессию, если с последнего обновления наступил новый день (по Москве).
// Иначе возвращает текущую сессию без изменений.
func (s *RedisSessionStore) Refresh(ctx context.Context, sessionID uuid.UUID, expiresAt time.Time) (_ *domain.Session, operationErr error) {
	started := time.Now()
	defer func() { s.logOperation(ctx, "session.refresh", started, operationErr) }()

	key := sessionKey(sessionID)

	var result *domain.Session

	err := s.client.Dedicated(func(client rueidis.DedicatedClient) error {
		defer func() { _ = client.Do(ctx, client.B().Unwatch().Build()).Error() }()

		for range refreshMaxAttempts {
			if err := client.Do(ctx, client.B().Watch().Key(key).Build()).Error(); err != nil {
				return err
			}

			raw, err := client.Do(ctx, client.B().Get().Key(key).Build()).ToString()
			if rueidis.IsRedisNil(err) {
				return domain.ErrSessionNotFound
			}

			if err != nil {
				return err
			}

			var current sessionDTO
			if err = json.Unmarshal([]byte(raw), &current); err != nil {
				return err
			}

			now := time.Now()
			current.ExpiresAt = current.effectiveExpiry(s.ttl)
			if !current.ExpiresAt.After(now) {
				return domain.ErrSessionNotFound
			}

			if sessionpolicy.NeedsRefresh(current.LastRefreshedAt, now) {
				if !expiresAt.After(now) {
					return domain.ErrSessionNotFound
				}

				current.ExpiresAt = expiresAt.UTC().Truncate(time.Millisecond)
				current.LastRefreshedAt = now.UTC().Truncate(time.Millisecond)

				data, encodeErr := json.Marshal(current)
				if encodeErr != nil {
					return encodeErr
				}

				replies := client.DoMulti(ctx,
					client.B().Multi().Build(),
					client.B().Set().Key(key).Value(string(data)).Xx().PxatMillisecondsTimestamp(current.ExpiresAt.UnixMilli()).Build(),
					client.B().Exec().Build(),
				)

				retry := false

				for i, reply := range replies {
					if replyErr := reply.Error(); replyErr != nil {
						if i == len(replies)-1 && rueidis.IsRedisNil(replyErr) {
							retry = true
							break
						}

						return replyErr
					}
				}

				if retry {
					continue
				}
			}

			result = &domain.Session{
				ID:              current.ID,
				UserID:          current.UserID,
				Role:            current.Role,
				ExpiresAt:       current.ExpiresAt,
				LastRefreshedAt: current.LastRefreshedAt,
			}

			return nil
		}

		return errors.New("session refresh transaction retry limit exceeded")
	})
	if err != nil {
		return nil, fmt.Errorf("refresh session: %w", err)
	}

	return result, nil
}
