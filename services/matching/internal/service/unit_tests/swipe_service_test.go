package service

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	. "dating-app/services/matching/internal/service"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

func TestSwipeActionsAndChat(t *testing.T) {

	for _, action := range []model.SwipeAction{model.SwipeLike, model.SwipeDislike, model.SwipeSuperLike} {

		t.Run(string(action), func(t *testing.T) {

			ctrl := gomock.NewController(t)
			profiles, repo, chat := NewMockProfileProvider(ctrl), NewMockSwipeRepository(ctrl), NewMockChatProvider(ctrl)
			swipe := &model.Swipe{AuthorID: 1, TargetID: 2, Action: action, IdempotencyKey: uuid.NewString()}
			result := &model.SwipeResult{TargetID: 2, Action: action, Superlikes: model.SuperlikesBalance{Balance: 4, Version: 2}}

			if action == model.SwipeSuperLike {
				result.Match = &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}
			}

			get := repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), swipe.IdempotencyKey).Return(nil, nil)
			profileCall := profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).
				Return(map[int64]model.Profile{1: profileFixture(1), 2: profileFixture(2)}, nil).After(get)
			save := repo.EXPECT().SaveSwipeAndMatch(gomock.Any(), swipe, int64(101), int64(102)).Return(result, nil).After(profileCall)

			if result.Match != nil {
				chat.EXPECT().EnsureChat(gomock.Any(), int64(20), int64(1), int64(2), result.Match.Reason).Return(int64(30), true, nil).After(save)
			}

			got, err := NewSwipeService(repo, profiles, chat, nil).Swipe(context.Background(), swipe)

			if err != nil || got != result {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
		})
	}
}

func TestSwipeRetriesChatWithoutSpendingAgain(t *testing.T) {

	ctrl := gomock.NewController(t)
	profiles, repo, chat := NewMockProfileProvider(ctrl), NewMockSwipeRepository(ctrl), NewMockChatProvider(ctrl)
	swipe := &model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: uuid.NewString()}
	result := &model.SwipeResult{TargetID: 2, Action: model.SwipeSuperLike, Match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}}
	gomock.InOrder(
		repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), swipe.IdempotencyKey).Return(nil, nil),
		profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).
			Return(map[int64]model.Profile{1: profileFixture(1), 2: profileFixture(2)}, nil),
		repo.EXPECT().SaveSwipeAndMatch(gomock.Any(), swipe, int64(101), int64(102)).Return(result, nil),
		chat.EXPECT().EnsureChat(gomock.Any(), int64(20), int64(1), int64(2), result.Match.Reason).Return(int64(0), false, errFailure),
		repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), swipe.IdempotencyKey).Return(result, nil),
		chat.EXPECT().EnsureChat(gomock.Any(), int64(20), int64(1), int64(2), result.Match.Reason).Return(int64(30), true, nil),
	)
	svc := NewSwipeService(repo, profiles, chat, nil)

	if _, err := svc.Swipe(context.Background(), swipe); !errors.Is(err, model.ErrChatUnavailable) || !errors.Is(err, errFailure) {
		t.Fatalf("chat error lost: %v", err)
	}

	if got, err := svc.Swipe(context.Background(), swipe); err != nil || !got.Match.Created {
		t.Fatalf("retry lost stored result: %v, %v", got, err)
	}
}

func TestSwipeCachedConflict(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSwipeRepository(ctrl)
	swipe := &model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: uuid.NewString()}
	repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), swipe.IdempotencyKey).
		Return(&model.SwipeResult{TargetID: 3, Action: model.SwipeSuperLike}, nil)
	_, err := NewSwipeService(repo, NewMockProfileProvider(ctrl), NewMockChatProvider(ctrl), nil).Swipe(context.Background(), swipe)

	if !errors.Is(err, model.ErrIdempotencyConflict) {
		t.Fatalf("expected conflict: %v", err)
	}
}

func TestSwipeRepositoryError(t *testing.T) {

	ctrl := gomock.NewController(t)
	profiles, repo, chat := NewMockProfileProvider(ctrl), NewMockSwipeRepository(ctrl), NewMockChatProvider(ctrl)
	swipe := &model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeLike, IdempotencyKey: uuid.NewString()}
	repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), swipe.IdempotencyKey).Return(nil, nil)
	profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).
		Return(map[int64]model.Profile{1: profileFixture(1), 2: profileFixture(2)}, nil)
	repo.EXPECT().SaveSwipeAndMatch(gomock.Any(), swipe, int64(101), int64(102)).Return(nil, errFailure)

	if _, err := NewSwipeService(repo, profiles, chat, nil).Swipe(context.Background(), swipe); !errors.Is(err, errFailure) {
		t.Fatalf("repository error lost: %v", err)
	}
}

func TestSwipeValidation(t *testing.T) {

	key := uuid.NewString()

	for _, swipe := range []*model.Swipe{
		nil,
		{AuthorID: 0, TargetID: 2, Action: model.SwipeLike, IdempotencyKey: key},
		{AuthorID: 1, TargetID: -1, Action: model.SwipeLike, IdempotencyKey: key},
		{AuthorID: 1, TargetID: 1, Action: model.SwipeLike, IdempotencyKey: key},
		{AuthorID: 1, TargetID: 2, Action: "unknown", IdempotencyKey: key},
		{AuthorID: 1, TargetID: 2, Action: model.SwipeLike},
	} {

		ctrl := gomock.NewController(t)
		svc := NewSwipeService(NewMockSwipeRepository(ctrl), NewMockProfileProvider(ctrl), NewMockChatProvider(ctrl), nil)

		if _, err := svc.Swipe(context.Background(), swipe); !errors.Is(err, model.ErrInvalidSwipe) {
			t.Fatalf("invalid swipe accepted: %v", err)
		}
	}
}
