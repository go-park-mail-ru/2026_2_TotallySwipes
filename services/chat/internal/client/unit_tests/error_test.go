package client_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/chat/internal/client"
	"dating-app/services/chat/internal/model"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"

	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestProfileAdapterMapsDependencyErrors(t *testing.T) {

	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"unavailable", status.Error(codes.Unavailable, "private address"), model.ErrProfileUnavailable},
		{"canceled RPC", status.Error(codes.Canceled, "canceled"), context.Canceled},
		{"deadline RPC", status.Error(codes.DeadlineExceeded, "timeout"), context.DeadlineExceeded},
		{"canceled context", context.Canceled, context.Canceled},
		{"deadline context", context.DeadlineExceeded, context.DeadlineExceeded},
		{"invalid adapter request", status.Error(codes.InvalidArgument, "invalid ids"), model.ErrProfileRequestFailed},
		{"unexpected server failure", status.Error(codes.Internal, "private details"), model.ErrProfileRequestFailed},
		{"unknown failure", errors.New("private details"), model.ErrProfileRequestFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {

			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			rpc.EXPECT().GetProfileChatSummaries(gomock.Any(), &profilepb.GetProfileChatSummariesRequest{UserIds: []int64{7}}).Return(nil, tc.err)

			_, err := client.NewProfileAdapter(rpc).GetChatProfiles(context.Background(), []int64{7})

			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v want=%v", err, tc.want)
			}

			if _, ok := status.FromError(err); ok {
				t.Fatalf("transport error escaped adapter: %v", err)
			}
		})
	}
}

func TestAuthAdapterMapsUnexpectedAndContextErrors(t *testing.T) {

	for _, tc := range []struct {
		err  error
		want error
	}{
		{status.Error(codes.Internal, "private details"), model.ErrAuthRequestFailed},
		{status.Error(codes.Canceled, "canceled"), context.Canceled},
		{status.Error(codes.DeadlineExceeded, "timeout"), context.DeadlineExceeded},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {

			rpc := &stubAuthClient{err: tc.err}
			err := client.NewAuthAdapter(rpc, time.Second).BlockUser(context.Background(), 7, 42)

			if !errors.Is(err, tc.want) {
				t.Fatalf("error=%v want=%v", err, tc.want)
			}
		})
	}
}
