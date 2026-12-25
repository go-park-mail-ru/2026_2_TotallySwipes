package service_test

import (
	"context"
	"testing"

	"dating-app/services/chat/internal/model"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

func TestPublishUserEvent(t *testing.T) {

	for _, tc := range []struct {
		name    string
		payload model.ChatEventPayload
		want    error
	}{
		{name: "balance", payload: model.SuperlikesBalanceUpdated{Balance: 7, Version: 14}},
		{name: "zero balance", payload: model.SuperlikesBalanceUpdated{Balance: 0, Version: 15}},
		{name: "match", payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}},
		{name: "mutual match", payload: model.MatchCreated{MatchID: 123, CreationReason: "mutial_like"}},
		{name: "broker failure", payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}, want: errDependency},
	} {

		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)
			event := model.ChatEvent{EventID: uuid.NewString(), Payload: tc.payload}
			ctx := context.Background()
			f.broker.EXPECT().Publish(ctx, int64(42), event).Return(tc.want)

			assertError(t, f.svc.PublishUserEvent(ctx, 42, event), tc.want)
		})
	}
}

func TestPublishUserEventValidation(t *testing.T) {

	validID := uuid.NewString()

	for _, tc := range []struct {
		name    string
		userID  int64
		eventID string
		payload model.ChatEventPayload
		want    error
	}{
		{name: "invalid user", eventID: validID, payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}, want: model.ErrInvalidUserID},
		{name: "missing event ID", userID: 42, payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}, want: model.ErrInvalidUserEvent},
		{name: "invalid event ID", userID: 42, eventID: "bad-id", payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}, want: model.ErrInvalidUserEvent},
		{name: "zero UUID", userID: 42, eventID: uuid.Nil.String(), payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}, want: model.ErrInvalidUserEvent},
		{name: "missing payload", userID: 42, eventID: validID, want: model.ErrInvalidUserEvent},
		{name: "disallowed event", userID: 42, eventID: validID, payload: model.ChatCreated{}, want: model.ErrInvalidUserEvent},
		{name: "negative balance", userID: 42, eventID: validID, payload: model.SuperlikesBalanceUpdated{Balance: -1, Version: 1}, want: model.ErrInvalidUserEvent},
		{name: "zero version", userID: 42, eventID: validID, payload: model.SuperlikesBalanceUpdated{Balance: 1}, want: model.ErrInvalidUserEvent},
		{name: "negative version", userID: 42, eventID: validID, payload: model.SuperlikesBalanceUpdated{Version: -1}, want: model.ErrInvalidUserEvent},
		{name: "invalid match", userID: 42, eventID: validID, payload: model.MatchCreated{}, want: model.ErrInvalidMatchID},
	} {

		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)
			err := f.svc.PublishUserEvent(context.Background(), tc.userID, model.ChatEvent{EventID: tc.eventID, Payload: tc.payload})
			assertError(t, err, tc.want)
		})
	}
}

func TestPublishUserEventCanceled(t *testing.T) {

	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := f.svc.PublishUserEvent(ctx, 42, model.ChatEvent{EventID: uuid.NewString(), Payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}})
	assertError(t, err, context.Canceled)
}

func TestPublishUserEventKeepsMatchingEventID(t *testing.T) {

	f := newFixture(t)
	event := model.ChatEvent{EventID: uuid.NewString(), Payload: model.MatchCreated{MatchID: 123, CreationReason: "super_like"}}
	f.broker.EXPECT().Publish(gomock.Any(), int64(42), event).Return(nil).Times(2)

	for i := 0; i < 2; i++ {
		assertError(t, f.svc.PublishUserEvent(context.Background(), 42, event), nil)
	}
}
