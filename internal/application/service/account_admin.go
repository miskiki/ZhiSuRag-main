package service

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
	"golang.org/x/crypto/bcrypt"
)

var ErrDelegatedPasswordResetForbidden = errors.New("password reset requires a super administrator")

type accountAdminRepository interface {
	SetAccountAdmin(context.Context, string, bool) error
	RecordAccountActivity(context.Context, string, time.Time) error
	AccountOverview(context.Context, time.Time) (types.AccountOverview, error)
	ResetDelegatedAccountPassword(context.Context, string, string, bool) (bool, error)
}

func (s *userService) SetAccountAdmin(ctx context.Context, id string, enabled bool) error {
	return s.userRepo.(accountAdminRepository).SetAccountAdmin(ctx, id, enabled)
}

func (s *userService) RecordAccountActivity(ctx context.Context, id string) error {
	return s.userRepo.(accountAdminRepository).RecordAccountActivity(ctx, id, time.Now())
}

func (s *userService) AccountOverview(ctx context.Context) (types.AccountOverview, error) {
	return s.userRepo.(accountAdminRepository).AccountOverview(ctx, time.Now().Add(-5*time.Minute))
}

func (s *userService) ResetDelegatedAccountPassword(ctx context.Context, id, password string) error {
	if err := ValidatePasswordPolicy(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	changed, err := s.userRepo.(accountAdminRepository).ResetDelegatedAccountPassword(ctx, id, string(hash), enterpriseaccess.Enabled())
	if err == nil && !changed {
		return ErrDelegatedPasswordResetForbidden
	}
	return err
}
