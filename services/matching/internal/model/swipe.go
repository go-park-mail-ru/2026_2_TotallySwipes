package model

type SwipeAction string

type MatchCreationReason string

const (
	MatchCreationReasonMutualLike MatchCreationReason = "mutial_like"
	MatchCreationReasonSuperLike  MatchCreationReason = "super_like"
)

const (
	SwipeLike      SwipeAction = "like"
	SwipeDislike   SwipeAction = "dislike"
	SwipeSuperLike SwipeAction = "super_like"
)

type Swipe struct {
	TargetID       int64
	AuthorID       int64
	Action         SwipeAction
	IdempotencyKey string
}

type SwipeMatch struct {
	MatchID int64
	Created bool
	Reason  MatchCreationReason
}

type SwipeResult struct {
	Replayed   bool
	TargetID   int64
	Action     SwipeAction
	Superlikes SuperlikesBalance
	Match      *SwipeMatch
}

type InsufficientSuperlikesError struct {
	Balance SuperlikesBalance
}

func (e *InsufficientSuperlikesError) Error() string {
	return ErrInsufficientSuperlikes.Error()
}

func (e *InsufficientSuperlikesError) Unwrap() error {
	return ErrInsufficientSuperlikes
}
