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

func TestSwipePublishesCommittedEvents(t *testing.T) {

	for _, tc := range []struct {
		name       string
		action     model.SwipeAction
		match      *model.SwipeMatch
		replayed   bool
		earlyRetry bool
		publishErr error
		chatErr    error
		wantEvents int
	}{
		{name: "superlike", action: model.SwipeSuperLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}, wantEvents: 3},
		{name: "mutual like", action: model.SwipeLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonMutualLike}, wantEvents: 2},
		{name: "existing match", action: model.SwipeLike, match: &model.SwipeMatch{MatchID: 20}},
		{name: "like without match", action: model.SwipeLike},
		{name: "dislike", action: model.SwipeDislike},
		{name: "repeat before profile", action: model.SwipeSuperLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}, earlyRetry: true},
		{name: "concurrent repeat", action: model.SwipeSuperLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}, replayed: true},
		{name: "publisher fails", action: model.SwipeSuperLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}, publishErr: errors.New("chat unavailable"), wantEvents: 3},
		{name: "ensure chat fails", action: model.SwipeSuperLike, match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: model.MatchCreationReasonSuperLike}, chatErr: errors.New("ensure failed"), wantEvents: 3},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo, profiles, chat := NewMockSwipeRepository(ctrl), NewMockProfileProvider(ctrl), NewMockChatProvider(ctrl)
			publisher := NewMockEventPublisher(ctrl)
			command := &model.Swipe{AuthorID: 1, TargetID: 2, Action: tc.action, IdempotencyKey: uuid.NewString()}
			result := &model.SwipeResult{TargetID: 2, Action: tc.action, Match: tc.match, Replayed: tc.replayed, Superlikes: model.SuperlikesBalance{Balance: 4, Version: 13}}
			committed := false

			if tc.earlyRetry {
				repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), command.IdempotencyKey).Return(result, nil)
			} else {
				repo.EXPECT().GetSwipeOperation(gomock.Any(), int64(1), command.IdempotencyKey).Return(nil, nil)
				profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).
					Return(map[int64]model.Profile{1: profileFixture(1), 2: profileFixture(2)}, nil)
				repo.EXPECT().SaveSwipeAndMatch(gomock.Any(), command, int64(101), int64(102)).
					DoAndReturn(func(context.Context, *model.Swipe, int64, int64) (*model.SwipeResult, error) {
						committed = true
						return result, nil
					})
			}

			var events []model.Event

			if tc.wantEvents > 0 {
				publisher.EXPECT().Publish(gomock.Any(), gomock.Any()).Times(tc.wantEvents).
					DoAndReturn(func(_ context.Context, event model.Event) error {

						if !committed {
							t.Fatal("event published before repository success")
						}

						events = append(events, event)
						return tc.publishErr
					})
			}

			if tc.match != nil {
				chat.EXPECT().EnsureChat(gomock.Any(), int64(20), int64(1), int64(2), result.Match.Reason).Return(int64(30), true, tc.chatErr)
			}

			got, err := NewSwipeService(repo, profiles, chat, publisher).Swipe(context.Background(), command)

			if tc.chatErr != nil {

				if !errors.Is(err, tc.chatErr) {
					t.Fatalf("lost ensure error: %v", err)
				}

			} else if err != nil || got != result {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}

			ids := make(map[string]bool)
			matchRecipients := make(map[int64]bool)

			for _, event := range events {

				if _, err := uuid.Parse(event.EventID); err != nil || ids[event.EventID] {
					t.Fatalf("invalid or repeated event ID: %q", event.EventID)
				}

				ids[event.EventID] = true

				switch payload := event.Payload.(type) {

				case model.SuperlikesBalanceUpdated:

					if event.UserID != 1 || payload.Balance != 4 || payload.Version != 13 {
						t.Fatalf("wrong balance event: %+v", event)
					}

				case model.MatchCreated:

					if payload.MatchID != 20 || payload.CreationReason != tc.match.Reason {
						t.Fatalf("wrong match event: %+v", event)
					}

					matchRecipients[event.UserID] = true
				}
			}

			if tc.wantEvents >= 2 && (!matchRecipients[1] || !matchRecipients[2] || len(matchRecipients) != 2) {
				t.Fatalf("wrong match recipients: %v", matchRecipients)
			}
		})
	}
}
