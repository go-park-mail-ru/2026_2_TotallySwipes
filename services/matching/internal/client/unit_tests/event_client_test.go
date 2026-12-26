package client_test

import (
	"context"
	"errors"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/matching/internal/client"
	"dating-app/services/matching/internal/model"

	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func TestPublishUserEventMapping(t *testing.T) {

	for _, tc := range []struct {
		name    string
		payload model.EventPayload
		request *chatpb.PublishUserEventRequest
	}{
		{
			name: "balance", payload: model.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: "event-id", Payload: &chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated{
				SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			}},
		},
		{
			name: "match", payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: "event-id", Payload: &chatpb.PublishUserEventRequest_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"},
			}},
		},
		{
			name: "mutual match", payload: model.MatchCreated{MatchID: 123, CreationReason: "mutial_like"},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: "event-id", Payload: &chatpb.PublishUserEventRequest_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "mutial_like"},
			}},
		},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			rpc := NewMockChatServiceClient(ctrl)
			rpc.EXPECT().PublishUserEvent(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, request *chatpb.PublishUserEventRequest, _ ...grpc.CallOption) (*chatpb.PublishUserEventResponse, error) {

					if !proto.Equal(request, tc.request) {
						t.Fatalf("got %v, want %v", request, tc.request)
					}

					return &chatpb.PublishUserEventResponse{}, nil
				})

			err := client.NewChatAdapter(rpc).Publish(context.Background(), model.Event{UserID: 42, EventID: "event-id", Payload: tc.payload})

			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPublishUserEventErrors(t *testing.T) {

	for _, tc := range []struct {
		name     string
		response *chatpb.PublishUserEventResponse
		err      error
	}{
		{name: "unavailable", err: status.Error(codes.Unavailable, "chat unavailable")},
		{name: "missing response"},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			rpc := NewMockChatServiceClient(ctrl)
			rpc.EXPECT().PublishUserEvent(gomock.Any(), gomock.Any()).Return(tc.response, tc.err)
			err := client.NewChatAdapter(rpc).Publish(context.Background(), model.Event{UserID: 42, EventID: "event-id", Payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}})

			if err == nil || tc.err != nil && !errors.Is(err, model.ErrChatUnavailable) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestPublishUserEventRejectsMissingPayload(t *testing.T) {

	ctrl := gomock.NewController(t)
	err := client.NewChatAdapter(NewMockChatServiceClient(ctrl)).Publish(context.Background(), model.Event{})

	if err == nil {
		t.Fatal("missing payload accepted")
	}
}
