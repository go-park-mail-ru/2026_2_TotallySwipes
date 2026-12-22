package dto

import "dating-app/services/gateway/internal/model"

//easyjson:json
type SwipeActionRequest struct {
	TargetID int64  `json:"target_user_id"`
	Action   string `json:"action"`
}

func (r SwipeActionRequest) Validate() map[string]string {

	errs := make(map[string]string)

	if r.TargetID <= 0 {
		errs["target_user_id"] = "Идентификатор пользователя должен быть положительным"
	}

	switch r.Action {
	case "like", "dislike", "super_like":
	default:
		errs["action"] = "Допустимые действия: like, dislike, super_like"
	}

	return errs
}

//easyjson:json
type SwipeMatchResponse struct {
	MatchID int64  `json:"match_id"`
	Created bool   `json:"created"`
	Reason  string `json:"reason"`
}

//easyjson:json
type SwipeResultResponse struct {
	TargetID   int64                     `json:"target_user_id"`
	Action     string                    `json:"action"`
	Superlikes SuperlikesBalanceResponse `json:"superlikes"`
	Match      *SwipeMatchResponse       `json:"match"`
}

func NewSwipeResult(result *model.SwipeResult) SwipeResultResponse {

	response := SwipeResultResponse{TargetID: result.TargetID, Action: string(result.Action), Superlikes: NewSuperlikesBalance(&result.Superlikes)}

	if result.Match != nil {
		response.Match = &SwipeMatchResponse{MatchID: result.Match.MatchID, Created: result.Match.Created, Reason: result.Match.Reason}
	}

	return response
}

//easyjson:json
type SwipeConflictResponse struct {
	Error      ErrorBody                 `json:"error"`
	Superlikes SuperlikesBalanceResponse `json:"superlikes"`
}
