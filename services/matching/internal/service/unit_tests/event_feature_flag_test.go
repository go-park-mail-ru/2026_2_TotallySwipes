package service

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	. "dating-app/services/matching/internal/service"
	"go.uber.org/mock/gomock"
)

type stubTimepadSettings struct {
	enabled map[int64]bool
	limit   int
	asked   int
}

func (s *stubTimepadSettings) TimepadEnabled(userID int64) bool {

	s.asked++

	return s.enabled[userID]
}

func (s *stubTimepadSettings) EventsLimit() int {

	return s.limit
}

func TestEventServiceTimepadDisabledForInitiator(t *testing.T) {

	ctrl := gomock.NewController(t)
	provider, matches, repo := NewMockEventProvider(ctrl), NewMockEventMatchRepository(ctrl), NewMockEventRepository(ctrl)
	svc := NewEventService(provider, matches, repo, &stubTimepadSettings{enabled: map[int64]bool{10: false}})
	ctx := context.Background()

	matches.EXPECT().GetParticipants(ctx, int64(10), int64(42)).Return([2]int64{10, 20}, nil)
	repo.EXPECT().GetActive(ctx, int64(42)).Return(nil, nil)

	_, _, err := svc.SearchEventsByCity(ctx, 10, 42, "Москва")

	if !errors.Is(err, model.ErrFeatureDisabled) {
		t.Fatalf("want ErrFeatureDisabled, got %v", err)
	}
}

func TestEventServiceExistingSearchIgnoresFlag(t *testing.T) {

	ctrl := gomock.NewController(t)
	provider, matches, repo := NewMockEventProvider(ctrl), NewMockEventMatchRepository(ctrl), NewMockEventRepository(ctrl)
	settings := &stubTimepadSettings{enabled: map[int64]bool{20: false}}
	svc := NewEventService(provider, matches, repo, settings)
	ctx := context.Background()

	matches.EXPECT().GetParticipants(ctx, int64(20), int64(42)).Return([2]int64{10, 20}, nil)
	repo.EXPECT().GetActive(ctx, int64(42)).Return(eventSearchFixture(), nil)

	state, created, err := svc.SearchEventsByCity(ctx, 20, 42, "Москва")

	if err != nil || created || state == nil {
		t.Fatalf("second participant must open the existing search: state=%v created=%v err=%v", state, created, err)
	}

	if settings.asked != 0 {
		t.Fatal("flag must not be checked for an existing search")
	}
}

func TestEventServiceEventsLimitFromSettings(t *testing.T) {

	ctrl := gomock.NewController(t)
	provider, matches, repo := NewMockEventProvider(ctrl), NewMockEventMatchRepository(ctrl), NewMockEventRepository(ctrl)
	svc := NewEventService(provider, matches, repo, &stubTimepadSettings{enabled: map[int64]bool{10: true}, limit: 3})
	ctx := context.Background()

	matches.EXPECT().GetParticipants(ctx, int64(10), int64(42)).Return([2]int64{10, 20}, nil)
	repo.EXPECT().GetActive(ctx, int64(42)).Return(nil, nil)
	provider.EXPECT().GetEvents(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, q *model.EventQuery) (*model.EventPage, error) {

		if *q.Limit != 3 {
			t.Fatalf("limit = %d, want 3", *q.Limit)
		}

		return &model.EventPage{Total: 1, Events: []model.Event{{ID: 1, Name: "a"}}}, nil
	})
	repo.EXPECT().CreateSearch(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, s *model.PlaceSearch) (*model.PlaceSearch, bool, error) {

		return s, true, nil
	})

	if _, _, err := svc.SearchEventsByCity(ctx, 10, 42, "Москва"); err != nil {
		t.Fatal(err)
	}
}
