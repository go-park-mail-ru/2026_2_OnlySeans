package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	passwordutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/password"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/utils"
)

type UserClient interface {
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
}

type AuthUseCase interface {
	IssueSession(ctx context.Context, userID int64, role accountrole.Role) (*domain.Session, error)
	Login(ctx context.Context, email, password string) (*domain.Session, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
	CheckSession(ctx context.Context, sessionID uuid.UUID) (UserInfo, error)
	RefreshSession(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
}

type UserInfo struct {
	ExpiresAt       time.Time
	LastRefreshedAt time.Time
	UserID          int64
	Role            accountrole.Role
}

type passwordHasher interface {
	Hash(password string) (string, error)
}

type BusinessMetrics interface {
	RecordBusinessOutcome(operation string, success bool)
}

type authUseCase struct {
	userClient       UserClient
	sessionUC        SessionUseCase
	passwordVerifier domain.PasswordVerifier
	metrics          BusinessMetrics
	dummyHash        string
}

func NewAuthUseCase(uc UserClient, suc SessionUseCase, verifier domain.PasswordVerifier, metrics BusinessMetrics) AuthUseCase {
	var dummyHash string
	if hasher, ok := verifier.(passwordHasher); ok {
		dummyHash, _ = hasher.Hash("dummy")
	} else {
		dummyHash, _ = (&passwordutil.BcryptPasswordService{}).Hash("dummy")
	}

	return &authUseCase{
		userClient:       uc,
		sessionUC:        suc,
		passwordVerifier: verifier,
		dummyHash:        dummyHash,
		metrics:          metrics,
	}
}

func (u *authUseCase) IssueSession(ctx context.Context, userID int64, role accountrole.Role) (*domain.Session, error) {
	createdSession, err := u.sessionUC.Create(ctx, domain.UserID(userID), role)
	u.metrics.RecordBusinessOutcome("auth.issueSession", err == nil)

	if err != nil {
		return nil, fmt.Errorf("failed to issue session: %w", err)
	}

	return &createdSession, nil
}

func (u *authUseCase) Login(ctx context.Context, email, password string) (_ *domain.Session, err error) {
	defer func() {
		u.metrics.RecordBusinessOutcome("auth.login", err == nil)
	}()

	email = strings.TrimSpace(email)

	if err := utils.ValidateEmail(email); err != nil {
		return nil, err
	}

	if err := utils.ValidatePasswordLength(password); err != nil {
		return nil, err
	}

	currUser, err := u.userClient.GetUserByEmail(ctx, email)
	if errors.Is(err, domain.ErrUserNotFound) {
		_ = u.passwordVerifier.Verify(password, u.dummyHash)
		return nil, domain.ErrInvalidCredentials
	}

	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}

	if err := u.passwordVerifier.Verify(password, currUser.PasswordHash); err != nil {
		if errors.Is(err, passwordutil.ErrPasswordMismatch) {
			return nil, domain.ErrInvalidCredentials
		}

		return nil, fmt.Errorf("verify password: %w", err)
	}

	createdSession, err := u.sessionUC.Create(ctx, currUser.ID, currUser.Role)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	return &createdSession, nil
}

func (u *authUseCase) Logout(ctx context.Context, sessionID uuid.UUID) error {
	err := u.sessionUC.Delete(ctx, sessionID)
	u.metrics.RecordBusinessOutcome("auth.logout", err == nil)

	if err != nil {
		return fmt.Errorf("failed to destroy session: %w", err)
	}

	return nil
}

func (u *authUseCase) CheckSession(ctx context.Context, sessionID uuid.UUID) (UserInfo, error) {
	session, err := u.sessionUC.Check(ctx, sessionID)
	u.metrics.RecordBusinessOutcome("auth.checkSession", err == nil)

	if err != nil {
		return UserInfo{}, err
	}

	return UserInfo{
		UserID:          int64(session.UserID),
		ExpiresAt:       session.ExpiresAt,
		LastRefreshedAt: session.LastRefreshedAt,
		Role:            session.Role,
	}, nil
}

func (u *authUseCase) RefreshSession(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	session, err := u.sessionUC.Refresh(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("refresh session: %w", err)
	}

	return &session, nil
}
