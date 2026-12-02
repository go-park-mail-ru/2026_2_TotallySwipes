package client_test

import (
	"context"
	"errors"
	"testing"
	"time"

	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	"dating-app/services/chat/internal/client"
	"dating-app/services/chat/internal/model"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubAuthClient struct {
	authpb.AuthServiceClient
	request  *authpb.BlockUserRequest
	err      error
	deadline bool
}

func (s *stubAuthClient) BlockUser(ctx context.Context, request *authpb.BlockUserRequest, _ ...grpc.CallOption) (*authpb.BlockUserResponse, error) {

	s.request = request
	_, s.deadline = ctx.Deadline()

	return &authpb.BlockUserResponse{}, s.err
}

func TestAuthAdapterBlockUser(t *testing.T) {

	remote := &stubAuthClient{}
	adapter := client.NewAuthAdapter(remote, time.Second)

	if err := adapter.BlockUser(context.Background(), 7, 42); err != nil {
		t.Fatal(err)
	}

	if remote.request.GetActorId() != 7 || remote.request.GetUserId() != 42 || !remote.deadline {
		t.Fatalf("wrong request or missing timeout: %v", remote.request)
	}

	remote.err = status.Error(codes.PermissionDenied, "not admin")

	if err := adapter.BlockUser(context.Background(), 7, 42); !errors.Is(err, model.ErrReportAdminRequired) {
		t.Fatalf("permission error lost: %v", err)
	}

	remote.err = status.Error(codes.Unavailable, "unavailable")

	if err := adapter.BlockUser(context.Background(), 7, 42); !errors.Is(err, model.ErrReportAuthUnavailable) {
		t.Fatalf("unexpected dependency error: %v", err)
	}
}
