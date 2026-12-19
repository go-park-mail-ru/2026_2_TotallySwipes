package mapper

import (
	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"fmt"
)

func SwipeToProto(swipe *model.Swipe) (*matchpb.SwipeRequest, error) {
	if swipe == nil {
		return nil, fmt.Errorf("missing swipe")
	}

	var action matchpb.SwipeAction
	switch swipe.Action {
	case model.SwipeLike:
		action = matchpb.SwipeAction_SWIPE_ACTION_LIKE
	case model.SwipeDislike:
		action = matchpb.SwipeAction_SWIPE_ACTION_DISLIKE
	case model.SwipeSuperLike:
		action = matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE
	default:
		return nil, fmt.Errorf("unknown swipe action: %q", swipe.Action)
	}

	return &matchpb.SwipeRequest{UserId: swipe.AuthorID, TargetUserId: swipe.TargetID, Action: action, IdempotencyKey: swipe.IdempotencyKey}, nil
}

func SwipeResultFromProto(response *matchpb.SwipeResponse) (*model.SwipeResult, error) {

	if response == nil || response.GetSuperlikes() == nil {
		return nil, fmt.Errorf("proto: missing swipe response or superlikes balance")
	}

	if response.GetTargetUserId() <= 0 || response.GetSuperlikes().GetBalance() < 0 || response.GetSuperlikes().GetVersion() < 0 {
		return nil, fmt.Errorf("proto: invalid swipe result")
	}

	var action model.SwipeAction

	switch response.GetAction() {
	case matchpb.SwipeAction_SWIPE_ACTION_LIKE:
		action = model.SwipeLike
	case matchpb.SwipeAction_SWIPE_ACTION_DISLIKE:
		action = model.SwipeDislike
	case matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE:
		action = model.SwipeSuperLike
	default:
		return nil, fmt.Errorf("proto: invalid swipe action")
	}

	result := &model.SwipeResult{
		TargetID: response.GetTargetUserId(), Action: action,
		Superlikes: model.SuperlikesBalance{Balance: response.GetSuperlikes().GetBalance(), Version: response.GetSuperlikes().GetVersion()},
	}

	if match := response.GetMatch(); match != nil {

		if match.GetMatchId() <= 0 || (match.GetReason() != "mutial_like" && match.GetReason() != "super_like") {
			return nil, fmt.Errorf("proto: invalid swipe match")
		}

		result.Match = &model.SwipeMatch{MatchID: match.GetMatchId(), Created: match.GetCreated(), Reason: match.GetReason()}
	}

	return result, nil
}
