package grpc_test

import (
	"context"
	"errors"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	delivery "dating-app/services/chat/internal/delivery/grpc"
	"dating-app/services/chat/internal/model"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func TestPublishUserEventMapping(t *testing.T) {

	eventID := uuid.NewString()

	for _, tc := range []struct {
		name    string
		request *chatpb.PublishUserEventRequest
		payload model.ChatEventPayload
	}{
		{
			name: "balance", payload: model.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: eventID, Payload: &chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated{
				SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			}},
		},
		{
			name: "match", payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: eventID, Payload: &chatpb.PublishUserEventRequest_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"},
			}},
		},
		{
			name: "mutual match", payload: model.MatchCreated{MatchID: 123, CreationReason: "mutial_like"},
			request: &chatpb.PublishUserEventRequest{UserId: 42, EventId: eventID, Payload: &chatpb.PublishUserEventRequest_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "mutial_like"},
			}},
		},
	} {

		t.Run(tc.name, func(t *testing.T) {

			svc := NewMockChatService(gomock.NewController(t))
			ctx := context.Background()
			svc.EXPECT().PublishUserEvent(ctx, int64(42), model.ChatEvent{EventID: eventID, Payload: tc.payload}).Return(nil)
			response, err := delivery.NewChatHandler(svc).PublishUserEvent(ctx, tc.request)

			if err != nil || response == nil {
				t.Fatalf("unexpected result: %v, %v", response, err)
			}
		})
	}
}

func TestPublishUserEventRejectsMissingPayload(t *testing.T) {

	for _, request := range []*chatpb.PublishUserEventRequest{
		nil,
		{},
		{Payload: &chatpb.PublishUserEventRequest_MatchCreated{}},
		{Payload: &chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated{}},
		{Payload: (*chatpb.PublishUserEventRequest_MatchCreated)(nil)},
		{Payload: (*chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated)(nil)},
	} {
		svc := NewMockChatService(gomock.NewController(t))
		response, err := delivery.NewChatHandler(svc).PublishUserEvent(context.Background(), request)

		if response != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("unexpected result: %v, %v", response, err)
		}
	}
}

func TestPublishUserEventErrors(t *testing.T) {

	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{err: model.ErrInvalidUserID, code: codes.InvalidArgument},
		{err: model.ErrInvalidUserEvent, code: codes.InvalidArgument},
		{err: model.ErrInvalidMatchID, code: codes.InvalidArgument},
		{err: context.Canceled, code: codes.Canceled},
		{err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{err: errors.New("broker failed"), code: codes.Internal},
	} {
		svc := NewMockChatService(gomock.NewController(t))
		svc.EXPECT().PublishUserEvent(gomock.Any(), int64(42), gomock.Any()).Return(tc.err)
		response, err := delivery.NewChatHandler(svc).PublishUserEvent(context.Background(), &chatpb.PublishUserEventRequest{
			UserId: 42, EventId: uuid.NewString(), Payload: &chatpb.PublishUserEventRequest_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"}},
		})

		if response != nil || status.Code(err) != tc.code {
			t.Fatalf("unexpected result: %v, %v", response, err)
		}
	}
}

func TestSubscribeUserEventMapping(t *testing.T) {

	eventID := uuid.NewString()
	svc := NewMockChatService(gomock.NewController(t))
	ctx := context.Background()
	sub := &subscription{events: []*model.ChatEvent{
		{EventID: eventID, Payload: model.SuperlikesBalanceUpdated{Balance: 0, Version: 14}},
		{EventID: eventID, Payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}},
	}}
	svc.EXPECT().SubscribeEvents(ctx, int64(42)).Return(sub, nil)
	stream := &serverStream{ctx: ctx}
	err := delivery.NewChatHandler(svc).SubscribeEvents(&chatpb.SubscribeEventsRequest{UserId: 42}, stream)

	if err != nil || len(stream.sent) != 2 || !sub.closed {
		t.Fatalf("unexpected stream: %v, %v", stream.sent, err)
	}

	want := []*chatpb.ChatEvent{
		{EventId: eventID, Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 0, Version: 14}}},
		{EventId: eventID, Payload: &chatpb.ChatEvent_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"}}},
	}

	for i := range want {

		if !proto.Equal(stream.sent[i], want[i]) {
			t.Fatalf("got %v, want %v", stream.sent[i], want[i])
		}
	}
}
