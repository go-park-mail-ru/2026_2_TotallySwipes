package client

import (
	"context"
	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	"dating-app/services/chat/internal/model"
	"google.golang.org/grpc/codes"
	"time"
)

type AuthAdapter struct {
	client  authpb.AuthServiceClient
	timeout time.Duration
}

func NewAuthAdapter(client authpb.AuthServiceClient, timeout time.Duration) *AuthAdapter {
	return &AuthAdapter{client: client, timeout: timeout}
}

func (a *AuthAdapter) BlockUser(ctx context.Context, adminID, userID int64) error {

	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	_, err := a.client.BlockUser(ctx, &authpb.BlockUserRequest{ActorId: adminID, UserId: userID})

	return mapClientError(ctx, err, map[codes.Code]error{
		codes.PermissionDenied: model.ErrReportAdminRequired,
		codes.Unavailable:      model.ErrReportAuthUnavailable,
	}, model.ErrAuthRequestFailed)
}
