package grpc_test

import (
	"context"
	"testing"

	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	delivery "dating-app/services/matching/internal/delivery/grpc"
	"dating-app/services/matching/internal/model"

	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMeetupAvailabilityRPC(t *testing.T) {

	for _, tc := range []struct {
		name    string
		result  *model.MeetupAvailability
		err     error
		code    codes.Code
		request *matchpb.GetMeetupAvailabilityRequest
	}{
		{name: "same city", result: &model.MeetupAvailability{CanMeetup: true}, request: &matchpb.GetMeetupAvailabilityRequest{UserId: 7, MatchId: 123}},
		{name: "different or missing city", result: &model.MeetupAvailability{}, request: &matchpb.GetMeetupAvailabilityRequest{UserId: 7, MatchId: 123}},
		{name: "foreign match", err: model.ErrMatchNotFound, code: codes.NotFound, request: &matchpb.GetMeetupAvailabilityRequest{UserId: 7, MatchId: 123}},
		{name: "invalid ID", err: model.ErrInvalidMatchesRequest, code: codes.InvalidArgument, request: &matchpb.GetMeetupAvailabilityRequest{UserId: 7}},
		{name: "missing result", code: codes.Internal, request: &matchpb.GetMeetupAvailabilityRequest{UserId: 7, MatchId: 123}},
		{name: "missing request", code: codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := NewMockMatchService(gomock.NewController(t))
			ctx := context.Background()

			if tc.request != nil {
				svc.EXPECT().GetMeetupAvailability(ctx, tc.request.GetUserId(), tc.request.GetMatchId()).Return(tc.result, tc.err)
			}

			got, err := delivery.NewMatchHandler(svc, nil, nil, nil, nil).GetMeetupAvailability(ctx, tc.request)

			if status.Code(err) != tc.code {
				t.Fatalf("code=%v, want %v; error=%v", status.Code(err), tc.code, err)
			}

			if tc.code == codes.OK {
				if got == nil || got.GetCanMeetup() != tc.result.CanMeetup {
					t.Fatalf("got %+v; want %+v", got, tc.result)
				}
			} else if got != nil {
				t.Fatalf("unexpected result: %+v", got)
			}
		})
	}
}
