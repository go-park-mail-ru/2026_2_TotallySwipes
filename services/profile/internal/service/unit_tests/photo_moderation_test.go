package service

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/profile/internal/model"
	. "dating-app/services/profile/internal/service"
	"go.uber.org/mock/gomock"
)

func allowingModerator(ctrl *gomock.Controller) *MockPhotoModerator {
	moderator := NewMockPhotoModerator(ctrl)
	moderator.EXPECT().Analyze(gomock.Any(), gomock.Any()).Return(&model.PhotoModerationResult{Allowed: true}, nil).AnyTimes()
	return moderator
}

func TestAddPhotoModerationBeforeStorage(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockProfileRepository(ctrl)
	files := NewMockPhotoStorage(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)
	moderator := NewMockPhotoModerator(ctrl)
	ctx := context.Background()
	upload := model.PhotoUpload{Data: []byte("image"), Ext: ".png"}

	gomock.InOrder(
		moderator.EXPECT().Analyze(ctx, upload.Data).Return(&model.PhotoModerationResult{Allowed: true}, nil),
		files.EXPECT().Save(ctx, upload.Data, upload.Ext).Return("photos/new.png", nil),
		repo.EXPECT().AddPhoto(ctx, int64(7), "photos/new.png", model.MaxPhotos).Return(nil),
		repo.EXPECT().GetByUserIDCurrentProfile(ctx, int64(7)).Return(&model.Profile{}, nil),
	)

	_, err := NewProfileService(repo, urls, files, nil, moderator).AddPhoto(ctx, 7, upload)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddPhotoStopsOnModerationFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *model.PhotoModerationResult
		err    error
		want   error
	}{
		{name: "nudity", result: &model.PhotoModerationResult{NudityDetected: true}, want: model.ErrPhotoRejected},
		{name: "animal", result: &model.PhotoModerationResult{AnimalDetected: true}, want: model.ErrPhotoAnimalRejected},
		{name: "reference", result: &model.PhotoModerationResult{BlockedImageMatch: true}, want: model.ErrPhotoRejected},
		{name: "unavailable", err: model.ErrPhotoModerationUnavailable, want: model.ErrPhotoModerationUnavailable},
		{name: "full", err: model.ErrPhotoModerationQueueFull, want: model.ErrPhotoModerationQueueFull},
		{name: "timeout", err: model.ErrPhotoModerationTimeout, want: model.ErrPhotoModerationTimeout},
		{name: "canceled", err: context.Canceled, want: context.Canceled},
		{name: "empty response", want: model.ErrInvalidPhotoModerationResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			moderator := NewMockPhotoModerator(ctrl)
			upload := model.PhotoUpload{Data: []byte("image"), Ext: ".png"}
			moderator.EXPECT().Analyze(gomock.Any(), upload.Data).Return(tc.result, tc.err)
			svc := NewProfileService(NewMockProfileRepository(ctrl), NewMockPhotoURLProvider(ctrl), NewMockPhotoStorage(ctrl), nil, moderator)
			photos, err := svc.AddPhoto(context.Background(), 7, upload)
			if photos != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got %+v, %v; want %v", photos, err, tc.want)
			}
		})
	}
}

func TestAddPhotoRequiresModerator(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc := NewProfileService(NewMockProfileRepository(ctrl), NewMockPhotoURLProvider(ctrl), NewMockPhotoStorage(ctrl), nil, nil)
	upload := model.PhotoUpload{Data: []byte("image"), Ext: ".png"}

	photos, err := svc.AddPhoto(context.Background(), 7, upload)
	if photos != nil || !errors.Is(err, model.ErrPhotoModerationUnavailable) {
		t.Fatalf("got %+v, %v", photos, err)
	}
}
