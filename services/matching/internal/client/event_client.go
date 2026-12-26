package client

import (
	"context"
	"fmt"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/matching/internal/model"
)

func (a *ChatAdapter) Publish(ctx context.Context, event model.Event) error {
	request := &chatpb.PublishUserEventRequest{
		UserId:  event.UserID,
		EventId: event.EventID,
	}

	switch payload := event.Payload.(type) {
	case model.SuperlikesBalanceUpdated:
		request.Payload = &chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated{
			SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{
				Balance: payload.Balance,
				Version: payload.Version,
			},
		}
	case model.MatchCreated:
		request.Payload = &chatpb.PublishUserEventRequest_MatchCreated{
			MatchCreated: &chatpb.MatchCreated{MatchId: payload.MatchID, CreationReason: string(payload.CreationReason)},
		}
	default:
		return fmt.Errorf("unsupported user event payload: %T", event.Payload)
	}

	response, err := a.client.PublishUserEvent(ctx, request)
	if err != nil {
		return fmt.Errorf("publish user event: %w: %w", model.ErrChatUnavailable, err)
	}

	if response == nil {
		return fmt.Errorf("proto: missing publish user event response")
	}

	return nil
}
