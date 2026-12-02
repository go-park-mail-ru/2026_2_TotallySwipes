package client_test

import (
	"context"
	"dating-app/services/chat/internal/client"
	"dating-app/services/chat/internal/model"
	pb "dating-app/services/profile/api/gen/go/profile/v1"
	"errors"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func profilePtr[T any](v T) *T { return &v }
func TestGetChatProfiles(t *testing.T) {
	for _, name := range []string{"empty input", "success", "rpc error", "missing response", "missing profile"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			ids := []int64{7, 8}
			response := &pb.GetProfileChatSummariesResponse{Profiles: []*pb.ProfileChatSummary{{UserId: 7, Name: profilePtr("Anna"), Age: profilePtr(int32(25)), PhotoUrl: profilePtr("photo"), Tags: []string{"music"}}, {UserId: 8}}}
			remote := status.Error(codes.Unavailable, "private profile connection details")
			var want error
			var rpcErr error
			switch name {
			case "empty input":
				ids = nil
			case "rpc error":
				want = model.ErrProfileUnavailable
				rpcErr = remote
			case "missing response":
				response = nil
			case "missing profile":
				response.Profiles = []*pb.ProfileChatSummary{nil}
			}
			if len(ids) > 0 {
				rpc.EXPECT().GetProfileChatSummaries(ctx, &pb.GetProfileChatSummariesRequest{UserIds: ids}).Return(response, rpcErr)
			}
			got, err := client.NewProfileAdapter(rpc).GetChatProfiles(ctx, ids)
			if name == "missing response" || name == "missing profile" {
				if err == nil {
					t.Fatal("expected malformed-response error")
				}
				return
			}
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if want != nil {
				return
			}
			if name == "empty input" {
				if got != nil {
					t.Fatal(got)
				}
				return
			}
			if len(got) != 2 || got[7].UserID != 7 || *got[7].Name != "Anna" || *got[7].Age != 25 || *got[7].AvatarURL != "photo" || got[7].Tags[0] != "music" || got[8].Age != nil {
				t.Fatal(got)
			}
		})
	}
}
