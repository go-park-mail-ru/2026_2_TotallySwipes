package service

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	. "dating-app/services/matching/internal/service"

	"go.uber.org/mock/gomock"
)

func TestMeetupAvailabilityCities(t *testing.T) {

	for _, tc := range []struct {
		name        string
		userID      int64
		firstCity   *string
		secondCity  *string
		missingUser int64
		want        bool
	}{
		{name: "same city", userID: 1, firstCity: ptr("Москва"), secondCity: ptr("Москва"), want: true},
		{name: "case and spaces", userID: 1, firstCity: ptr(" Москва "), secondCity: ptr("мОСКВА\t"), want: true},
		{name: "second participant", userID: 2, firstCity: ptr("Москва"), secondCity: ptr("Москва"), want: true},
		{name: "different cities", userID: 1, firstCity: ptr("Москва"), secondCity: ptr("Казань")},
		{name: "missing first city", userID: 1, secondCity: ptr("Москва")},
		{name: "missing second city", userID: 1, firstCity: ptr("Москва")},
		{name: "both missing", userID: 1},
		{name: "empty city", userID: 1, firstCity: ptr(""), secondCity: ptr("Москва")},
		{name: "spaces only", userID: 1, firstCity: ptr(" \t"), secondCity: ptr(" ")},
		{name: "missing first profile", userID: 1, firstCity: ptr("Москва"), secondCity: ptr("Москва"), missingUser: 1},
		{name: "missing second profile", userID: 1, firstCity: ptr("Москва"), secondCity: ptr("Москва"), missingUser: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo, profiles := NewMockMatchRepository(ctrl), NewMockProfileProvider(ctrl)
			repo.EXPECT().GetParticipants(gomock.Any(), tc.userID, int64(123)).Return([2]int64{1, 2}, nil)
			items := map[int64]model.Profile{1: {City: tc.firstCity}, 2: {City: tc.secondCity}}
			delete(items, tc.missingUser)
			profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).Return(items, nil)

			got, err := NewMatchService(repo, profiles, nil, nil).GetMeetupAvailability(context.Background(), tc.userID, 123)

			if err != nil || got == nil || got.CanMeetup != tc.want {
				t.Fatalf("got %+v, %v; want can_meetup=%v", got, err, tc.want)
			}
		})
	}
}

func TestMeetupAvailabilityErrors(t *testing.T) {

	for _, tc := range []struct {
		name       string
		userID     int64
		matchID    int64
		repoErr    error
		profileErr error
		want       error
	}{
		{name: "invalid user", matchID: 123, want: model.ErrInvalidMatchesRequest},
		{name: "negative user", userID: -1, matchID: 123, want: model.ErrInvalidMatchesRequest},
		{name: "invalid match", userID: 1, want: model.ErrInvalidMatchesRequest},
		{name: "negative match", userID: 1, matchID: -1, want: model.ErrInvalidMatchesRequest},
		{name: "unknown or foreign match", userID: 1, matchID: 123, repoErr: model.ErrNotFound, want: model.ErrMatchNotFound},
		{name: "repository unavailable", userID: 1, matchID: 123, repoErr: errFailure, want: errFailure},
		{name: "profile unavailable", userID: 1, matchID: 123, profileErr: errFailure, want: errFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo, profiles := NewMockMatchRepository(ctrl), NewMockProfileProvider(ctrl)

			if tc.userID > 0 && tc.matchID > 0 {
				repo.EXPECT().GetParticipants(gomock.Any(), tc.userID, tc.matchID).Return([2]int64{1, 2}, tc.repoErr)

				if tc.repoErr == nil {
					profiles.EXPECT().GetProfilesBatch(gomock.Any(), []int64{1, 2}, model.MatchFilter{}).Return(nil, tc.profileErr)
				}
			}

			got, err := NewMatchService(repo, profiles, nil, nil).GetMeetupAvailability(context.Background(), tc.userID, tc.matchID)

			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got %+v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
