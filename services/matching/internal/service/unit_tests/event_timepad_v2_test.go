package service

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	. "dating-app/services/matching/internal/service"
	"go.uber.org/mock/gomock"
)

type stubTimepadV2Settings struct {
	enabled bool
	err     error
}

func (s stubTimepadV2Settings) TimepadV2(context.Context, int64) (bool, error) {

	return s.enabled, s.err
}

func TestEventServiceChoosesProviderByFlag(t *testing.T) {

	for name, tc := range map[string]struct {
		settings stubTimepadV2Settings
		useV2    bool
	}{
		"enabled":    {stubTimepadV2Settings{enabled: true}, true},
		"disabled":   {stubTimepadV2Settings{}, false},
		"flag error": {stubTimepadV2Settings{enabled: true, err: errors.New("down")}, false},
	} {
		t.Run(name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			old, v2 := NewMockEventProvider(ctrl), NewMockEventProvider(ctrl)
			matches, repo := NewMockEventMatchRepository(ctrl), NewMockEventRepository(ctrl)
			svc := NewEventService(old, matches, repo, nil).WithTimepadV2(v2, tc.settings)

			expected := old

			if tc.useV2 {
				expected = v2
			}

			matches.EXPECT().GetParticipants(gomock.Any(), int64(10), int64(42)).Return([2]int64{10, 20}, nil)
			repo.EXPECT().GetActive(gomock.Any(), int64(42)).Return(nil, nil)
			// пустой ответ: сервис может повторить запрос, но только тем же провайдером
			expected.EXPECT().GetEvents(gomock.Any(), gomock.Any()).Return(&model.EventPage{}, nil).MinTimes(1).MaxTimes(2)

			_, _, err := svc.SearchEventsByCity(context.Background(), 10, 42, "Москва")

			if !errors.Is(err, model.ErrNoEvents) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
