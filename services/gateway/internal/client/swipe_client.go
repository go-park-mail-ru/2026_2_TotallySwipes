package client

import (
	"context"
	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
)

type SwipeAdapter struct {
	client matchpb.MatchServiceClient
}

func NewSwipeAdapter(client matchpb.MatchServiceClient) *SwipeAdapter {
	return &SwipeAdapter{client: client}
}

func (a *SwipeAdapter) Swipe(ctx context.Context, swipe *model.Swipe) (*model.SwipeResult, error) {

	request, err := mapper.SwipeToProto(swipe)

	if err != nil {
		return nil, err
	}

	response, err := a.client.Swipe(ctx, request)

	if err != nil {
		return nil, superlikesRequestError(err)
	}

	return mapper.SwipeResultFromProto(response)
}
