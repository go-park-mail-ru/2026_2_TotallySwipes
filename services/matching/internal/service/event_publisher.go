package service

import (
	"context"
	"log/slog"

	"dating-app/services/matching/internal/model"

	"github.com/google/uuid"
)

type EventPublisher interface {
	Publish(ctx context.Context, event model.Event) error
}

func publishSuperlikesUpdated(ctx context.Context, publisher EventPublisher, userID int64, balance model.SuperlikesBalance) {
	publishEvent(ctx, publisher, userID, model.SuperlikesBalanceUpdated(balance))
}

func publishMatchCreated(ctx context.Context, publisher EventPublisher, matchID, firstUserID, secondUserID int64, reason model.MatchCreationReason) {
	for _, userID := range []int64{firstUserID, secondUserID} {
		publishEvent(ctx, publisher, userID, model.MatchCreated{MatchID: matchID, CreationReason: reason})
	}
}

func publishEvent(ctx context.Context, publisher EventPublisher, userID int64, payload model.EventPayload) {

	if publisher == nil {
		return
	}

	event := model.Event{
		EventID: uuid.NewString(),
		UserID:  userID,
		Payload: payload,
	}

	if err := publisher.Publish(ctx, event); err != nil {
		slog.ErrorContext(ctx, "failed to publish user event", "user_id", userID, "event_id", event.EventID, "error", err)
	}
}
