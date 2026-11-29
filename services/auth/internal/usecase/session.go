package usecase

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/repository"
	"github.com/google/uuid"
)

type SessionUseCase interface {
	Create(ctx context.Context, userID domain.UserID, role string) (domain.Session, error)
	Check(ctx context.Context, id uuid.UUID) (domain.Session, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type sessionUseCase struct {
	metrics     BusinessMetrics
	sessionRepo repository.SessionRepository
	sessionTTL  time.Duration
}

func NewSessionUseCase(sr repository.SessionRepository, ttl time.Duration, metrics BusinessMetrics) SessionUseCase {
	return &sessionUseCase{
		metrics:     metrics,
		sessionRepo: sr,
		sessionTTL:  ttl,
	}
}

func (s *sessionUseCase) Create(ctx context.Context, userID domain.UserID, role string) (_ domain.Session, operationErr error) {
	defer func() {
		s.metrics.RecordBusinessOutcome("auth.session.create", operationErr == nil)
	}()

	sessionID := uuid.New()
	expiresAt := time.Now().Add(s.sessionTTL)

	session := domain.Session{
		ID:        sessionID,
		UserID:    userID,
		Role:      role,
		ExpiresAt: expiresAt,
	}

	err := s.sessionRepo.Create(ctx, session)
	if err != nil {
		return domain.Session{}, err
	}

	return session, nil
}

func (s *sessionUseCase) Check(ctx context.Context, id uuid.UUID) (_ domain.Session, operationErr error) {
	defer func() {
		s.metrics.RecordBusinessOutcome("auth.session.check", operationErr == nil)
	}()

	session, err := s.sessionRepo.Get(ctx, id)
	if err != nil {
		return domain.Session{}, err
	}
	if session == nil {
		return domain.Session{}, domain.ErrSessionNotFound
	}

	if !session.ExpiresAt.After(time.Now()) {
		return domain.Session{}, domain.ErrSessionExpired
	}

	return *session, nil
}

func (s *sessionUseCase) Delete(ctx context.Context, id uuid.UUID) (operationErr error) {
	defer func() {
		s.metrics.RecordBusinessOutcome("auth.session.delete", operationErr == nil)
	}()

	return s.sessionRepo.Delete(ctx, id)
}
