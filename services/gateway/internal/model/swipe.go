package model

type SwipeAction string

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
	Reason  string
}

type SwipeResult struct {
	TargetID   int64
	Action     SwipeAction
	Superlikes SuperlikesBalance
	Match      *SwipeMatch
}
