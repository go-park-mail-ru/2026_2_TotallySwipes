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
	TargetID int64
	AuthorID int64
	Action   SwipeAction
}
