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
	// GetByUserIDs возвращает анкеты из списка, подходящие под filter, в порядке userIDs; без анкеты - пропуск.
	GetByUserIDs(ctx context.Context, userIDs []int64, filter *model.ProfilesFilter) ([]model.Profile, error)
}

type PhotoLimits interface {
	MaxPhotos(ctx context.Context) (int, error)
}

type ProfileService struct {
	profileRepo ProfileRepository
	photoURLs   PhotoURLProvider
	photos      PhotoStorage
	photoLimits PhotoLimits
	moderator   PhotoModerator
}

// NewProfileService создаёт сервис; без photoLimits действует model.MaxPhotos.
func NewProfileService(repo ProfileRepository, photoURLs PhotoURLProvider, photos PhotoStorage, photoLimits PhotoLimits, moderator PhotoModerator) *ProfileService {
	return &ProfileService{profileRepo: repo, photoURLs: photoURLs, photos: photos, photoLimits: photoLimits, moderator: moderator}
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
	if s.moderator == nil {
		return nil, model.ErrPhotoModerationUnavailable
	}

	limit, err := s.maxPhotos(ctx)
	if err != nil {
		return nil, err
	}

	result, err := s.moderator.Analyze(ctx, upload.Data)

	if err != nil {
		return nil, fmt.Errorf("add photo user id=%d: moderate: %w", userID, err)
	}

	if result == nil {
		return nil, model.ErrInvalidPhotoModerationResponse
	}

	if result.AnimalDetected {
		return nil, model.ErrPhotoAnimalRejected
	}

	if !result.Allowed {
		return nil, model.ErrPhotoRejected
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

// profileRequired переводит model.ErrNotFound в model.ErrProfileRequired (409 PROFILE_REQUIRED)
func profileRequired(err error) error {
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrProfileRequired
	}
	return err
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
