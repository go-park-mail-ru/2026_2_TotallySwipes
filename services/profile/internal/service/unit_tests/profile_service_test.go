package service

import (
	"context"
	"dating-app/services/profile/internal/model"
	"dating-app/services/profile/internal/service"
	. "dating-app/services/profile/internal/service"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
)

func TestAgeAt(t *testing.T) {
	type testCase struct {
		name         string
		birth, today time.Time
		want         int
	}
	date := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	tests := []testCase{
		{"before birthday", date(2000, 6, 15), date(2026, 6, 14), 25},
		{"on birthday", date(2000, 6, 15), date(2026, 6, 15), 26},
		{"after birthday", date(2000, 6, 15), date(2026, 6, 16), 26},
		{"previous month", date(2000, 6, 15), date(2026, 5, 20), 25},
		{"next month", date(2000, 6, 15), date(2026, 7, 1), 26},
		{"new year", date(2000, 12, 31), date(2026, 1, 1), 25},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := model.AgeAt(tc.birth, tc.today); got != tc.want {
				t.Fatalf("age=%d, want=%d", got, tc.want)
			}
		})
	}
}

func TestProfileServicePropagatesURLProviderError(t *testing.T) {
	failure := errors.New("URL provider failed")
	viewer := filledProfile(model.Profile{UserID: 7}, "Viewer")
	// Arrange
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	repo := NewMockProfileRepository(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)
	repo.EXPECT().GetByUserIDCurrentProfile(ctx, int64(7)).Return(&viewer, nil).Times(1)
	repo.EXPECT().GetCandidatesByCursorAndLimit(ctx, int64(7), 10, (*int64)(nil)).Return(feedCandidates(filledProfile(model.Profile{}, "Anna")), nil, nil).Times(1)
	urls.EXPECT().GetPhotoURL(ctx, "main.jpg").Return("", failure).Times(1)
	svc := NewProfileService(repo, urls, nil, nil, nil)
	// Act
	got, _, err := svc.SearchCandidates(ctx, 7, 10, nil)
	// Assert
	if got != nil || !errors.Is(err, failure) {
		t.Fatalf("candidates=%v, err=%v; want provider error", got, err)
	}
}

func filledProfile(p model.Profile, name string) model.Profile {
	if p.City == nil {
		city := "Москва"
		p.City = &city
	}
	birth := time.Now().AddDate(-25, -6, 0)
	sex, goal := model.SexFemale, model.DatingGoalRelationship
	p.CurrentVersion.ProfileFields = model.ProfileFields{Name: &name, BirthDate: &birth, Sex: &sex, DatingGoal: &goal}
	p.HasSearchFilter = true
	if len(p.Photos) == 0 {
		p.Photos = []model.Photo{{ID: 1, StorageKey: "main.jpg", Position: 1}}
	}
	return p
}

func TestProfileMissing(t *testing.T) {
	if got := (&model.Profile{}).Missing(); !reflect.DeepEqual(got, []string{"name", "birth_date", "sex", "dating_goal", "search_filter", "photos"}) {
		t.Fatalf("empty profile missing = %v", got)
	}
	p := filledProfile(model.Profile{}, "Anna")
	if got := p.Missing(); len(got) != 0 {
		t.Fatalf("filled profile missing = %v", got)
	}
	p.CurrentVersion.DatingGoal, p.HasSearchFilter, p.Photos = nil, false, nil
	if got := p.Missing(); !reflect.DeepEqual(got, []string{"dating_goal", "search_filter", "photos"}) {
		t.Fatalf("missing = %v", got)
	}
}

func TestProfilePatchApply(t *testing.T) {
	p := filledProfile(model.Profile{}, "Anna")
	about, newName := "привет", "Аня"
	p.CurrentVersion.AboutMe = &about

	got := model.ProfilePatch{Name: &newName}.Apply(p.CurrentVersion.ProfileFields)
	if *got.Name != "Аня" || got.AboutMe == nil || *got.Sex != model.SexFemale {
		t.Fatalf("patch must change only name: %+v", got)
	}
	if got := (model.ProfilePatch{AboutMe: model.Optional[string]{Set: true}}).Apply(p.CurrentVersion.ProfileFields); got.AboutMe != nil {
		t.Fatal("about_me must be cleared")
	}
	height := 175
	got = model.ProfilePatch{Height: model.Optional[int]{Set: true, Value: &height}}.Apply(p.CurrentVersion.ProfileFields)
	if *got.Height != 175 || got.AboutMe == nil {
		t.Fatalf("patch must change only height: %+v", got)
	}
	if !(model.ProfilePatch{}).IsEmpty() || (model.ProfilePatch{Smoking: model.Optional[model.Attitude]{Set: true}}).IsEmpty() {
		t.Fatal("IsEmpty is wrong")
	}
}

func TestProfileServiceSearchCandidatesSkipsIncompleteProfiles(t *testing.T) {
	viewer := filledProfile(model.Profile{UserID: 7}, "Viewer")
	incomplete := filledProfile(model.Profile{UserID: 30}, "Broken")
	incomplete.CurrentVersion.Name = nil
	// Arrange
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	repo := NewMockProfileRepository(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)
	repo.EXPECT().GetByUserIDCurrentProfile(ctx, int64(7)).Return(&viewer, nil).Times(1)
	repo.EXPECT().GetCandidatesByCursorAndLimit(ctx, int64(7), 10, (*int64)(nil)).Return(feedCandidates(incomplete, filledProfile(model.Profile{UserID: 31}, "Anna")), nil, nil).Times(1)
	urls.EXPECT().GetPhotoURL(ctx, "main.jpg").Return("https://media.example/cats/main.jpg", nil).Times(1)
	svc := NewProfileService(repo, urls, nil, nil, nil)
	// Act
	got, _, err := svc.SearchCandidates(ctx, 7, 10, nil)
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Profile.UserID != 31 {
		t.Fatalf("candidates = %+v", got)
	}
}

func feedCandidates(profiles ...model.Profile) []model.FeedCandidate {
	candidates := make([]model.FeedCandidate, len(profiles))
	for i, profile := range profiles {
		candidates[i] = model.FeedCandidate{Profile: profile}
	}
	return candidates
}

func TestProfileServiceGetMyProfilePhotoURLs(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("provider error=", fail), func(t *testing.T) {
			ctx := context.Background()
			failure := errors.New("signing failed")
			// Arrange
			ctrl := gomock.NewController(t)
			repo := NewMockProfileRepository(ctrl)
			provider := NewMockPhotoURLProvider(ctrl)
			repo.EXPECT().GetByUserIDCurrentProfile(ctx, int64(7)).Return(&model.Profile{Photos: []model.Photo{{ID: 1, StorageKey: "left.jpg"}}}, nil).Times(1)
			url := "https://storage.example/photos/left.jpg?signature=test"
			var providerErr error
			if fail {
				url = ""
				providerErr = failure
			}
			provider.EXPECT().GetPhotoURL(ctx, "left.jpg").Return(url, providerErr).Times(1)
			svc := NewProfileService(repo, provider, nil, nil, nil)
			// Act
			profile, err := svc.GetMyProfile(ctx, 7)
			// Assert
			if fail {
				if profile != nil || !errors.Is(err, failure) {
					t.Fatalf("profile=%v error=%v", profile, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if profile.Photos[0].URL != "https://storage.example/photos/left.jpg?signature=test" || profile.Photos[0].StorageKey != "left.jpg" {
				t.Fatalf("unexpected photo: %+v", profile.Photos[0])
			}
		})
	}
}

func TestProfileService_AddPhoto_SaveError(t *testing.T) {
	// Arrange
	ctrl := gomock.NewController(t)

	repo := NewMockProfileRepository(ctrl)
	photos := NewMockPhotoStorage(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)

	service := service.NewProfileService(repo, urls, photos, nil, allowingModerator(ctrl))

	ctx := context.Background()
	userID := int64(42)
	upload := model.PhotoUpload{
		Data: []byte("photo bytes"),
		Ext:  ".jpg",
	}

	wantErr := errors.New("storage unavalible")

	photos.EXPECT().
		Save(ctx, upload.Data, upload.Ext).Return("", wantErr).Times(1)

	// Act
	result, err := service.AddPhoto(ctx, userID, upload)

	// Assert
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected storage error, got %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil photos, got %#v", result)
	}
}

func TestProfileService_AddPhoto_RepositoryErrorDeleteFile(t *testing.T) {
	// Arrange
	ctrl := gomock.NewController(t)

	repo := NewMockProfileRepository(ctrl)
	photos := NewMockPhotoStorage(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)

	service := service.NewProfileService(repo, urls, photos, nil, allowingModerator(ctrl))

	ctx := context.Background()
	userID := int64(42)
	upload := model.PhotoUpload{
		Data: []byte("photo bytes"),
		Ext:  ".jpg",
	}

	key := "photos/test.jpg"
	wantErr := model.ErrPhotoLimit

	gomock.InOrder(
		photos.EXPECT().
			Save(ctx, upload.Data, upload.Ext).
			Return(key, nil).Times(1),
		repo.EXPECT().
			AddPhoto(ctx, userID, key, model.MaxPhotos).Return(wantErr).Times(1),

		photos.EXPECT().Delete(gomock.Any(), key).Return(nil).Times(1),
	)

	// Act
	result, err := service.AddPhoto(ctx, userID, upload)

	// Assert
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected photo limit error, got %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil photos, got %#v", result)
	}
}

func TestProfileService_GetMyProfile_ProfilePhotoOK(t *testing.T) {
	// Arrange
	ctrl := gomock.NewController(t)
	repo := NewMockProfileRepository(ctrl)
	urls := NewMockPhotoURLProvider(ctrl)

	profileService := service.NewProfileService(repo, urls, nil, nil, nil)
	userID := int64(42)
	ctx := context.Background()

	profile := &model.Profile{
		UserID: userID,
		Photos: []model.Photo{
			{ID: 1, StorageKey: "photos/cat1.jpg"},
			{ID: 2, StorageKey: "photos/cat2.jpg"},
		},
	}

	repo.EXPECT().
		GetByUserIDCurrentProfile(ctx, userID).
		Return(profile, nil).
		Times(1)

	urls.EXPECT().
		GetPhotoURL(ctx, "photos/cat1.jpg").
		Return("https://example.com/cat1.jpg", nil).
		Times(1)

	urls.EXPECT().
		GetPhotoURL(ctx, "photos/cat2.jpg").
		Return("https://example.com/cat2.jpg", nil).
		Times(1)

	// Act
	got, err := profileService.GetMyProfile(ctx, userID)
	// Assert
	if err != nil {
		t.Fatalf("GetMyProfile() error: %v", err)
	}

	if got == nil {
		t.Fatal("expected profile, got nil")
	}

	if got.UserID != userID {
		t.Fatalf("UserID = %d, want %d", got.UserID, userID)
	}

	wantPhotos := []model.Photo{
		{
			ID:         1,
			StorageKey: "photos/cat1.jpg",
			URL:        "https://example.com/cat1.jpg",
		},
		{
			ID:         2,
			StorageKey: "photos/cat2.jpg",
			URL:        "https://example.com/cat2.jpg",
		},
	}

	if !reflect.DeepEqual(got.Photos, wantPhotos) {
		t.Fatalf("Photos = %#v, want %#v", got.Photos, wantPhotos)
	}
}

func TestProfileServiceSearchCandidatesRequiresLocation(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockProfileRepository(ctrl)
	viewer := filledProfile(model.Profile{UserID: 7}, "Viewer")
	viewer.City = nil
	ctx := context.Background()
	repo.EXPECT().GetByUserIDCurrentProfile(ctx, int64(7)).Return(&viewer, nil)
	svc := NewProfileService(repo, NewMockPhotoURLProvider(ctrl), nil, nil, nil)
	got, _, err := svc.SearchCandidates(ctx, 7, 10, nil)
	if got != nil || !errors.Is(err, model.ErrLocationRequired) {
		t.Fatalf("candidates=%+v, err=%v; want LOCATION_REQUIRED", got, err)
	}
}
