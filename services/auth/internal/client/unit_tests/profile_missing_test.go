package client_test

import (
	"context"
	"dating-app/services/auth/internal/client"
	pb "dating-app/services/profile/api/gen/go/profile/v1"
	"errors"
	"go.uber.org/mock/gomock"
	"slices"
	"testing"
)

func TestProfileMissing(t *testing.T) {
	for _, name := range []string{"missing fields", "complete profile", "rpc error"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			remote := errors.New("profile unavailable")
			response := &pb.GetShortProfileResponse{Missing: []string{"name", "photos"}}
			var want error
			if name == "complete profile" {
				response.Missing = nil
			}
			if name == "rpc error" {
				want = remote
			}
			rpc.EXPECT().GetShortProfile(ctx, &pb.GetShortProfileRequest{UserId: 7}).Return(response, want)
			got, err := client.NewProfileMissing(rpc).Missing(ctx, 7)
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if want != nil {
				return
			}
			if !slices.Equal(got, response.Missing) {
				t.Fatalf("%v", got)
			}
			if len(got) > 0 {
				got[0] = "changed"
				if response.Missing[0] == "changed" {
					t.Fatal("result aliases RPC response")
				}
			}
		})
	}
}
