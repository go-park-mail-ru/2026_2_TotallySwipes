package service

import (
	"context"

	"dating-app/services/profile/internal/model"
)

type PhotoModerator interface {
	Analyze(ctx context.Context, data []byte) (*model.PhotoModerationResult, error)
}
