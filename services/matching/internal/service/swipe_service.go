package service

import (
	"context"
	"fmt"
	"strings"

	"dating-app/services/matching/internal/model"

	"github.com/google/uuid"
)

type SwipeRepository interface {
	GetSwipeOperation(ctx context.Context, userID int64, key string) (*model.SwipeResult, error)
	SaveSwipeAndMatch(ctx context.Context, swipe *model.Swipe, authorProfileID, targetProfileID int64) (*model.SwipeResult, error)
}

type SwipeService struct {
	repo      SwipeRepository
	profiles  ProfileProvider
	chat      ChatProvider
	publisher EventPublisher
}

func NewSwipeService(repo SwipeRepository, profiles ProfileProvider, chat ChatProvider, publisher EventPublisher) *SwipeService {

	return &SwipeService{repo: repo, profiles: profiles, chat: chat, publisher: publisher}
}

func (s *SwipeService) Swipe(ctx context.Context, swipe *model.Swipe) (*model.SwipeResult, error) {

	if swipe == nil || swipe.AuthorID <= 0 || swipe.TargetID <= 0 || swipe.AuthorID == swipe.TargetID {
		return nil, model.ErrInvalidSwipe
	}

	switch swipe.Action {
	case model.SwipeLike, model.SwipeSuperLike, model.SwipeDislike:
	default:
		return nil, model.ErrInvalidSwipe
	}

	key, err := uuid.Parse(swipe.IdempotencyKey)

	if err != nil || !strings.EqualFold(swipe.IdempotencyKey, key.String()) {
		return nil, model.ErrInvalidSwipe
	}

	command := *swipe
	command.IdempotencyKey = key.String()
	result, err := s.repo.GetSwipeOperation(ctx, command.AuthorID, command.IdempotencyKey)

	if err != nil {
		return nil, err
	}

	if result != nil {

		if result.TargetID != command.TargetID || result.Action != command.Action {
			return nil, model.ErrIdempotencyConflict
		}

		return s.ensureSwipeChat(ctx, &command, result)
	}

	profiles, err := s.profiles.GetProfilesBatch(ctx, []int64{command.AuthorID, command.TargetID}, model.MatchFilter{})

	if err != nil {
		return nil, fmt.Errorf("swipe profiles: %w", err)
	}

	author, exists := profiles[command.AuthorID]
	if !exists || len(author.Missing) > 0 {
		return nil, model.ErrProfileIncomplete
	}

	target, exists := profiles[command.TargetID]

	if !exists {
		return nil, model.ErrProfileNotFound
	}

	if author.ID <= 0 || target.ID <= 0 {
		return nil, fmt.Errorf("proto: missing profile_id for swipe")
	}

	result, err = s.repo.SaveSwipeAndMatch(ctx, &command, author.ID, target.ID)

	if err != nil {
		return nil, err
	}

	if result == nil {
		return nil, fmt.Errorf("missing swipe result")
	}

	if !result.Replayed {
		if result.Action == model.SwipeSuperLike {
			publishSuperlikesUpdated(ctx, s.publisher, command.AuthorID, result.Superlikes)
		}

		if result.Match != nil && result.Match.Created {
			publishMatchCreated(ctx, s.publisher, result.Match.MatchID, command.AuthorID, command.TargetID, result.Match.Reason)
		}
	}

	return s.ensureSwipeChat(ctx, &command, result)
}

func (s *SwipeService) ensureSwipeChat(ctx context.Context, swipe *model.Swipe, result *model.SwipeResult) (*model.SwipeResult, error) {

	if result.Match != nil {
		if _, _, err := s.chat.EnsureChat(ctx, result.Match.MatchID, swipe.AuthorID, swipe.TargetID, result.Match.Reason); err != nil {
			return nil, fmt.Errorf("ensure chat for match %d: %w: %w", result.Match.MatchID, model.ErrChatUnavailable, err)
		}
	}

	return result, nil
}
