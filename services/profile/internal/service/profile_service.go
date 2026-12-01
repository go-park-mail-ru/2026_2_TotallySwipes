package service

import (
	"context"
	"dating-app/services/profile/internal/model"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// PhotoStorage хранит файлы фотографий отдельно от их метаданных в БД.
type PhotoStorage interface {
	// Save сохраняет уже проверенное изображение data с расширением ext
	Save(ctx context.Context, data []byte, ext string) (key string, err error)
	// Delete удаляет файл по ключу. Отсутствие файла считается успехом,
	Delete(ctx context.Context, key string) error
}

// PhotoURLProvider формирует ссылки для просмотра фотографий по ключам хранилища.
type PhotoURLProvider interface {
	// GetPhotoURL возвращает ссылку, которая может иметь ограниченный срок действия.
	// Формирование ссылки не гарантирует существование файла в хранилище.
	GetPhotoURL(ctx context.Context, key string) (string, error)
}

type ProfileRepository interface {
	// GetByUserIDCurrentProfile возвращает анкету с тегами и фото или model.ErrNotFound.
	GetByUserIDCurrentProfile(ctx context.Context, userID int64) (*model.Profile, error)
	// PatchProfile сохраняет новую версию анкеты; ошибки model.ErrNotFound и model.ErrUnknownTag.
	PatchProfile(ctx context.Context, userID int64, patch *model.ProfilePatch) error
	// AddPhoto добавляет фото в конец; model.ErrPhotoLimit, если фото уже limit.
	AddPhoto(ctx context.Context, userID int64, storageKey string, limit int) error
	// DeletePhoto удаляет фото и возвращает ключ его файла; model.ErrPhotoNotFound и model.ErrLastPhoto.
	DeletePhoto(ctx context.Context, userID, photoID int64) (string, error)
	// ReorderPhotos задаёт порядок фото; model.ErrPhotoOrderMismatch, если набор id не совпадает с фото анкеты.
	ReorderPhotos(ctx context.Context, userID int64, photoIDs []int64) error
	// GetCandidatesByCursorAndLimit возвращает страницу заполненных анкет и курсор следующей (nil в конце).
	GetCandidatesByCursorAndLimit(ctx context.Context, userID int64, limit int, cursor *int64) ([]model.FeedCandidate, *int64, error)
	// GetMatchedProfile возвращает анкету targetID и id мэтча с viewerID; model.ErrNotFound, если мэтча нет.
	GetMatchedProfile(ctx context.Context, viewerID, targetID int64) (*model.Profile, int64, error)
	// GetByUserIDs возвращает анкеты из списка, подходящие под filter, в порядке userIDs; без анкеты - пропуск.
	GetByUserIDs(ctx context.Context, userIDs []int64, filter *model.ProfilesFilter) ([]model.Profile, error)
}

// PhotoLimits отдаёт лимит фото в анкете (profile.max_photos из OnlineConf).
type PhotoLimits interface {
	MaxPhotos(ctx context.Context) (int, error)
}

type ProfileService struct {
	profileRepo      ProfileRepository
	photoURLs        PhotoURLProvider
	photos           PhotoStorage
	compatibilitySvc CompatibilityService
	photoLimits      PhotoLimits
}

// NewProfileService создаёт сервис; без photoLimits действует model.MaxPhotos.
func NewProfileService(repo ProfileRepository, svc CompatibilityService, photoURLs PhotoURLProvider, photos PhotoStorage, photoLimits PhotoLimits) *ProfileService {
	return &ProfileService{profileRepo: repo, compatibilitySvc: svc, photoURLs: photoURLs, photos: photos, photoLimits: photoLimits}
}

func (s *ProfileService) maxPhotos(ctx context.Context) (int, error) {
	if s.photoLimits == nil {
		return model.MaxPhotos, nil
	}
	return s.photoLimits.MaxPhotos(ctx)
}

// GetMyProfile получает анкету пользователя целиком, с URL фотографий.
func (s *ProfileService) GetMyProfile(ctx context.Context, userID int64) (*model.Profile, error) {
	profile, err := s.profileRepo.GetByUserIDCurrentProfile(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get my profile user id=%d: %w", userID, profileRequired(err))
	}
	if err := s.fillPhotoURLs(ctx, profile.Photos); err != nil {
		return nil, fmt.Errorf("get my profile user id=%d: %w", userID, err)
	}
	return profile, nil
}

// UpdateProfile сохраняет новую версию анкеты с наложенным патчем.
func (s *ProfileService) UpdateProfile(ctx context.Context, userID int64, patch *model.ProfilePatch) (*model.Profile, error) {
	if err := s.profileRepo.PatchProfile(ctx, userID, patch); err != nil {
		return nil, fmt.Errorf("update profile user id=%d: %w", userID, profileRequired(err))
	}
	return s.GetMyProfile(ctx, userID)
}

// AddPhoto сохраняет файл и добавляет фото в конец списка анкеты.
func (s *ProfileService) AddPhoto(ctx context.Context, userID int64, upload model.PhotoUpload) ([]model.Photo, error) {
	limit, err := s.maxPhotos(ctx)
	if err != nil {
		return nil, err
	}

	key, err := s.photos.Save(ctx, upload.Data, upload.Ext)
	if err != nil {
		return nil, fmt.Errorf("add photo user id=%d: save file: %w", userID, err)
	}

	if err := s.profileRepo.AddPhoto(ctx, userID, key, limit); err != nil {
		s.deleteFile(ctx, key)
		return nil, fmt.Errorf("add photo user id=%d: %w", userID, profileRequired(err))
	}
	return s.myPhotos(ctx, userID)
}

// DeletePhoto удаляет фото анкеты и его файл.
func (s *ProfileService) DeletePhoto(ctx context.Context, userID, photoID int64) ([]model.Photo, error) {
	key, err := s.profileRepo.DeletePhoto(ctx, userID, photoID)
	if err != nil {
		return nil, fmt.Errorf("delete photo id=%d user id=%d: %w", photoID, userID, profileRequired(err))
	}
	// Запись уже удалена; если файл не удалился, он просто останется сиротой
	s.deleteFile(ctx, key)
	return s.myPhotos(ctx, userID)
}

// ReorderPhotos задаёт новый порядок фото анкеты; первое становится главным.
func (s *ProfileService) ReorderPhotos(ctx context.Context, userID int64, photoIDs []int64) ([]model.Photo, error) {
	if err := s.profileRepo.ReorderPhotos(ctx, userID, photoIDs); err != nil {
		return nil, fmt.Errorf("reorder photos user id=%d: %w", userID, profileRequired(err))
	}
	return s.myPhotos(ctx, userID)
}

// Missing возвращает обязательные поля, которых не хватает анкете пользователя.
func (s *ProfileService) Missing(ctx context.Context, userID int64) ([]string, error) {
	profile, err := s.profileRepo.GetByUserIDCurrentProfile(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("profile missing user id=%d: %w", userID, err)
	}
	return profile.Missing(), nil
}

func (s *ProfileService) myPhotos(ctx context.Context, userID int64) ([]model.Photo, error) {
	profile, err := s.GetMyProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	return profile.Photos, nil
}

func (s *ProfileService) fillPhotoURLs(ctx context.Context, photos []model.Photo) error {
	for i := range photos {
		url, err := s.photoURLs.GetPhotoURL(ctx, photos[i].StorageKey)
		if err != nil {
			return fmt.Errorf("photo id=%d url: %w", photos[i].ID, err)
		}
		photos[i].URL = url
	}
	return nil
}

func (s *ProfileService) deleteFile(ctx context.Context, key string) {
	if err := s.photos.Delete(context.WithoutCancel(ctx), key); err != nil {
		slog.ErrorContext(ctx, "delete photo file", "key", key, "error", err)
	}
}

// GetShortProfile получает краткий профиль: имя, возраст, главное фото, missing.
func (s *ProfileService) GetShortProfile(ctx context.Context, userID int64) (*model.ProfileShort, error) {
	profile, err := s.GetMyProfile(ctx, userID)
	if err != nil {
		return nil, err
	}

	fields := profile.CurrentVersion.ProfileFields
	short := &model.ProfileShort{
		City:    profile.City,
		UserID:  profile.UserID,
		Name:    fields.Name,
		Missing: profile.Missing(),
	}
	if fields.BirthDate != nil {
		age := model.AgeAt(*fields.BirthDate, time.Now())
		short.Age = &age
	}
	if len(profile.Photos) > 0 {
		short.MainPhotoURL = &profile.Photos[0].URL
	}
	return short, nil
}

// GetNextFeed формирует страницу анкет с возрастом, URL фото и совместимостью при наличии обоих векторов.
func (s *ProfileService) GetNextFeed(ctx context.Context, userID int64, limit int, cursor *int64) (*model.FeedPage, error) {

	userProfile, err := s.feedViewer(ctx, userID, limit, cursor)
	if err != nil {
		return nil, err
	}
	userVector, _ := feedBigFive(userProfile.CurrentPsycho)
	candidates, nextCursor, err := s.profileRepo.GetCandidatesByCursorAndLimit(ctx, userID, limit, cursor)

	if err != nil {
		return nil, fmt.Errorf("get feed profiles: %w", err)
	}

	page := &model.FeedPage{Items: make([]model.FeedItem, 0, len(candidates)), NextCursor: nextCursor}
	for _, candidate := range candidates {
		profile := candidate.Profile

		if missing := profile.Missing(); len(missing) > 0 {
			slog.Warn("feed: incomplete profile passed SQL filter", "user_id", profile.UserID, "missing", missing)
			continue
		}

		item, err := s.feedItem(ctx, &profile, userVector)
		if err != nil {
			return nil, fmt.Errorf("get feed: %w", err)
		}
		item.LikedMe = candidate.LikedMe

		page.Items = append(page.Items, item)
	}

	return page, nil
}

// GetMatchedProfile возвращает анкету собеседника только при наличии мэтча, иначе model.ErrProfileNotFound
func (s *ProfileService) GetMatchedProfile(ctx context.Context, viewerID, targetID int64) (*model.MatchedProfile, error) {
	if viewerID <= 0 || targetID <= 0 || viewerID == targetID {
		return nil, fmt.Errorf("get matched profile viewer=%d target=%d: %w", viewerID, targetID, model.ErrProfileNotFound)
	}

	profile, matchID, err := s.profileRepo.GetMatchedProfile(ctx, viewerID, targetID)
	if errors.Is(err, model.ErrNotFound) {
		return nil, fmt.Errorf("get matched profile viewer=%d target=%d: %w", viewerID, targetID, model.ErrProfileNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("get matched profile: %w", err)
	}
	if missing := profile.Missing(); len(missing) > 0 {
		slog.WarnContext(ctx, "matched profile is incomplete", "user_id", targetID, "missing", missing)
		return nil, fmt.Errorf("get matched profile user id=%d: incomplete: %w", targetID, model.ErrProfileNotFound)
	}

	var viewerVector *model.BigFive
	viewer, err := s.profileRepo.GetByUserIDCurrentProfile(ctx, viewerID)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, fmt.Errorf("get matched profile viewer: %w", err)
	}
	if viewer != nil {
		viewerVector, _ = feedBigFive(viewer.CurrentPsycho)
	}

	item, err := s.feedItem(ctx, profile, viewerVector)
	if err != nil {
		return nil, fmt.Errorf("get matched profile: %w", err)
	}
	item.LikedMe = true
	return &model.MatchedProfile{MatchID: matchID, Item: item}, nil
}

// feedItem собирает карточку заполненной анкеты: возраст, теги, URL фото и совместимость, если у обоих есть тест
func (s *ProfileService) feedItem(ctx context.Context, profile *model.Profile, viewerVector *model.BigFive) (model.FeedItem, error) {
	var compatibilityRes *float64
	if profileVector, ok := feedBigFive(profile.CurrentPsycho); ok && viewerVector != nil {
		compatibility, err := s.compatibilitySvc.CalculateDistance(*viewerVector, *profileVector)
		if err != nil {
			return model.FeedItem{}, fmt.Errorf("compatibility user id=%d: %w", profile.UserID, err)
		}
		compatibilityRes = &compatibility
	}

	fields := profile.CurrentVersion.ProfileFields
	item := model.FeedItem{
		City:          profile.City,
		UserID:        profile.UserID,
		Name:          *fields.Name,
		Age:           model.AgeAt(*fields.BirthDate, time.Now()),
		AboutMe:       fields.AboutMe,
		Education:     fields.Education,
		Work:          fields.Work,
		Smoking:       fields.Smoking,
		Alcohol:       fields.Alcohol,
		Height:        fields.Height,
		DatingGoal:    *fields.DatingGoal,
		Compatibility: compatibilityRes,
		Tags:          make([]string, 0, len(profile.Tags)),
		Photos:        make([]model.FeedPhoto, 0, len(profile.Photos)),
	}
	for _, tag := range profile.Tags {
		item.Tags = append(item.Tags, tag.Name)
	}
	for _, photo := range profile.Photos {
		url, err := s.photoURLs.GetPhotoURL(ctx, photo.StorageKey)
		if err != nil {
			return model.FeedItem{}, fmt.Errorf("photo id=%d: %w", photo.ID, err)
		}
		item.Photos = append(item.Photos, model.FeedPhoto{ID: photo.ID, URL: url})
	}
	return item, nil
}

// profileRequired переводит model.ErrNotFound в model.ErrProfileRequired (409 PROFILE_REQUIRED)
func profileRequired(err error) error {
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrProfileRequired
	}
	return err
}

// feedBigFive возвращает вектор, только если заданы все пять координат
func feedBigFive(psycho *model.ProfilePsycho) (*model.BigFive, bool) {
	if psycho == nil || psycho.Openness == nil || psycho.Conscientiousness == nil ||
		psycho.Extraversion == nil || psycho.Agreeableness == nil || psycho.Neuroticism == nil {
		return nil, false
	}
	return &model.BigFive{
		Openness: psycho.Openness, Conscientiousness: psycho.Conscientiousness,
		Extraversion: psycho.Extraversion, Agreeableness: psycho.Agreeableness,
		Neuroticism: psycho.Neuroticism,
	}, true
}

// MaxFeedLimit - наибольший размер страницы ленты.
const MaxFeedLimit = 10

// MaxProfilesBatch - наибольшее число анкет в одной пакетной выборке.
const MaxProfilesBatch = 200

// feedViewer проверяет параметры страницы ленты и что анкета зрителя заполнена и у неё указан город.
func (s *ProfileService) feedViewer(ctx context.Context, userID int64, limit int, cursor *int64) (*model.Profile, error) {
	if userID <= 0 || limit < 1 || limit > MaxFeedLimit || (cursor != nil && *cursor <= 0) {
		return nil, fmt.Errorf("%w: invalid user ID, limit or cursor", model.ErrInvalidFeedRequest)
	}

	userProfile, err := s.profileRepo.GetByUserIDCurrentProfile(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get feed viewer profile: %w", profileRequired(err))
	}

	if len(userProfile.Missing()) > 0 {
		return nil, fmt.Errorf("get feed user id=%d: profile incomplete: %w", userID, model.ErrProfileRequired)
	}
	if userProfile.City == nil {
		return nil, fmt.Errorf("get feed: %w", model.ErrLocationRequired)
	}
	return userProfile, nil
}

// SearchCandidates возвращает страницу заполненных анкет для ленты пользователя с URL фото и курсор следующей;
// совместимость и оформление карточек остаются на стороне вызывающего (сервис мэтчинга).
func (s *ProfileService) SearchCandidates(ctx context.Context, userID int64, limit int, cursor *int64) ([]model.FeedCandidate, *int64, error) {
	if _, err := s.feedViewer(ctx, userID, limit, cursor); err != nil {
		return nil, nil, err
	}

	candidates, nextCursor, err := s.profileRepo.GetCandidatesByCursorAndLimit(ctx, userID, limit, cursor)
	if err != nil {
		return nil, nil, fmt.Errorf("search candidates: %w", err)
	}

	result := make([]model.FeedCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if missing := candidate.Profile.Missing(); len(missing) > 0 {
			slog.WarnContext(ctx, "feed: incomplete profile passed SQL filter", "user_id", candidate.Profile.UserID, "missing", missing)
			continue
		}
		if err := s.fillPhotoURLs(ctx, candidate.Profile.Photos); err != nil {
			return nil, nil, fmt.Errorf("search candidates: %w", err)
		}
		result = append(result, candidate)
	}
	return result, nextCursor, nil
}

// GetProfilesBatch возвращает анкеты пользователей из списка с URL фото, подходящие под filter,
// в порядке userIDs; пользователи без анкеты пропускаются.
func (s *ProfileService) GetProfilesBatch(ctx context.Context, userIDs []int64, filter *model.ProfilesFilter) ([]model.Profile, error) {
	if len(userIDs) > MaxProfilesBatch {
		return nil, fmt.Errorf("get profiles batch: %d ids: %w", len(userIDs), model.ErrInvalidMatchesRequest)
	}
	for _, id := range userIDs {
		if id <= 0 {
			return nil, fmt.Errorf("get profiles batch: user id=%d: %w", id, model.ErrInvalidMatchesRequest)
		}
	}
	if filter != nil && filter.AgeFrom != nil && filter.AgeTo != nil && *filter.AgeFrom > *filter.AgeTo {
		return nil, fmt.Errorf("get profiles batch: age range: %w", model.ErrInvalidMatchesRequest)
	}

	profiles, err := s.profileRepo.GetByUserIDs(ctx, userIDs, filter)
	if err != nil {
		return nil, fmt.Errorf("get profiles batch: %w", err)
	}
	for i := range profiles {
		if err := s.fillPhotoURLs(ctx, profiles[i].Photos); err != nil {
			return nil, fmt.Errorf("get profiles batch: %w", err)
		}
	}
	return profiles, nil
}
