package client_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/grpcerr"
	"dating-app/services/gateway/internal/model"

	"google.golang.org/grpc"
)

// stubAuthClient отвечает на Register так, как ответил бы auth-сервис через grpcclient:
// ошибкой, восстановленной из gRPC-статуса.
type stubAuthClient struct {
	authpb.AuthServiceClient
	err error
}

func (s stubAuthClient) Register(context.Context, *authpb.RegisterRequest, ...grpc.CallOption) (*authpb.RegisterResponse, error) {
	return nil, s.err
}

func TestRegisterSessionNotOpenedRestoresUserID(t *testing.T) {
	missing := []string{"photos", "new_required_field"}
	remote := grpcerr.FromStatus(grpcerr.ToStatus(grpcerr.WithMetadata(model.ErrSessionNotOpened,
		map[string]string{grpcerr.MetadataUserID: "77", grpcerr.MetadataMissing: `["photos","new_required_field"]`})))
	adapter := client.NewAuthAdapter(stubAuthClient{err: remote})

	res, err := adapter.Register(context.Background(), model.RegisterInput{Email: "a@b.c", Password: "secret123"})
	if !errors.Is(err, model.ErrSessionNotOpened) {
		t.Fatalf("err = %v, want ErrSessionNotOpened", err)
	}
	if res.UserID != 77 || !slices.Equal(res.Missing, missing) {
		t.Fatalf("result = %+v, want user 77 with missing %v", res, missing)
	}
}

func TestRegisterSessionNotOpenedWithoutMissing(t *testing.T) {

	for _, raw := range []string{"", "invalid-json"} {
		t.Run(raw, func(t *testing.T) {

			remote := grpcerr.FromStatus(grpcerr.ToStatus(grpcerr.WithMetadata(model.ErrSessionNotOpened,
				map[string]string{grpcerr.MetadataUserID: "77", grpcerr.MetadataMissing: raw})))
			adapter := client.NewAuthAdapter(stubAuthClient{err: remote})

			res, err := adapter.Register(context.Background(), model.RegisterInput{Email: "a@b.c", Password: "secret123"})

			if !errors.Is(err, model.ErrSessionNotOpened) || res.UserID != 77 {
				t.Fatalf("result=%+v err=%v", res, err)
			}
		})
	}
}

func TestRegisterOtherErrorsReturnEmptyResult(t *testing.T) {
	remote := grpcerr.FromStatus(grpcerr.ToStatus(model.ErrEmailAlreadyExists))
	adapter := client.NewAuthAdapter(stubAuthClient{err: remote})

	res, err := adapter.Register(context.Background(), model.RegisterInput{Email: "a@b.c", Password: "secret123"})
	if !errors.Is(err, model.ErrEmailAlreadyExists) || res.UserID != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
