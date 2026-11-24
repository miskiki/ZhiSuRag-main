package service

import (
	"context"
	"errors"

	"github.com/Tencent/WeKnora/internal/types"
)

var ErrAccountDeletionPreviewUnavailable = errors.New("account deletion preview is unavailable")

func (s *userService) AccountDeletionPreview(ctx context.Context, userID string) (*types.AccountDeletionPreview, error) {
	repo, ok := s.userRepo.(interface {
		AccountDeletionPreview(context.Context, string) (*types.AccountDeletionPreview, error)
	})
	if !ok {
		return nil, ErrAccountDeletionPreviewUnavailable
	}
	return repo.AccountDeletionPreview(ctx, userID)
}
