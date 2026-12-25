package client_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/gateway/internal/client"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"

	"go.uber.org/mock/gomock"
)

func TestMatchAdapterMeetupAvailability(t *testing.T) {

	for _, tc := range []struct {
		name     string
		response *matchpb.GetMeetupAvailabilityResponse
		err      error
		wantErr  bool
	}{
		{name: "same city", response: &matchpb.GetMeetupAvailabilityResponse{CanMeetup: true}},
		{name: "different or missing city", response: &matchpb.GetMeetupAvailabilityResponse{}},
		{name: "RPC failure", err: errRPCFailure, wantErr: true},
		{name: "missing response", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {

			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			ctx := context.Background()
			rpc.EXPECT().GetMeetupAvailability(ctx, &matchpb.GetMeetupAvailabilityRequest{UserId: 7, MatchId: 123}).Return(tc.response, tc.err)
			got, err := client.NewMatchAdapter(rpc).GetMeetupAvailability(ctx, 7, 123)

			if (err != nil) != tc.wantErr || tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("unexpected error: %v", err)
			}

			if !tc.wantErr {
				if got == nil || got.CanMeetup != tc.response.CanMeetup {
					t.Fatalf("got %+v; want %+v", got, tc.response)
				}
			} else if got != nil {
				t.Fatalf("unexpected result: %+v", got)
			}
		})
	}
}
