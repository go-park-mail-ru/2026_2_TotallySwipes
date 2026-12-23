package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/validate"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

const (
	photoUploadMaxMemory = 1 << 20
	photoUploadMaxBody   = validate.PhotoMaxSize + 1<<20
)

type ProfileService interface {
	GetShortProfile(ctx context.Context, userID int64) (*model.ProfileShort, error)
	GetMyProfile(ctx context.Context, userID int64) (*model.Profile, error)
	UpdateProfile(ctx context.Context, userID int64, patch *model.ProfilePatch) (*model.Profile, error)
	AddPhoto(ctx context.Context, userID int64, upload model.PhotoUpload) ([]model.Photo, error)
	DeletePhoto(ctx context.Context, userID, photoID int64) ([]model.Photo, error)
	ReorderPhotos(ctx context.Context, userID int64, photoIDs []int64) ([]model.Photo, error)
}

// PhotoSettings - лимит и политика фото из OnlineConf
type PhotoSettings interface {
	PhotoSettings(ctx context.Context) (model.PhotoPolicy, int64, error)
}

type ProfileHandler struct {
	svc    ProfileService
	photos PhotoSettings
}

// NewProfileHandler создаёт хендлер; без photos действуют встроенные ограничения
func NewProfileHandler(svc ProfileService, photos PhotoSettings) *ProfileHandler {
	return &ProfileHandler{svc: svc, photos: photos}
}

const (
	codePhotoPolicy = "PHOTO_POLICY"
	codePhotoLimit  = "PHOTO_LIMIT"
)

var photoTypeTitles = map[string]string{"image/jpeg": "JPEG", "image/png": "PNG", "image/webp": "WEBP"}

// checkPhotoPolicy проверяет размер и формат файла по содержимому
func checkPhotoPolicy(data []byte, p model.PhotoPolicy) (string, bool) {
	if int64(len(data)) > p.MaxFileSizeMB<<20 {
		return fmt.Sprintf("Фото должно быть не больше %d МБ", p.MaxFileSizeMB), false
	}
	if !slices.Contains(p.AllowedMimeTypes, http.DetectContentType(data)) {
		titles := make([]string, 0, len(p.AllowedMimeTypes))
		for _, m := range p.AllowedMimeTypes {
			titles = append(titles, photoTypeTitles[m])
		}
		return "Поддерживаются форматы: " + strings.Join(titles, ", "), false
	}
	return "", true
}

// ShortProfile - GET /profile/me/short: имя, возраст, главное фото и missing
func (h *ProfileHandler) ShortProfile(w http.ResponseWriter, r *http.Request, userID int64) {
	short, err := h.svc.GetShortProfile(r.Context(), userID)
	if err != nil {
		writeServiceError(r.Context(), w, "get short profile", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewProfileShortResponse(short))
}

// Get - GET /profile/me: анкета целиком и список незаполненных обязательных полей
func (h *ProfileHandler) Get(w http.ResponseWriter, r *http.Request, userID int64) {
	profile, err := h.svc.GetMyProfile(r.Context(), userID)
	if err != nil {
		writeServiceError(r.Context(), w, "get my profile", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewProfileResponse(profile, time.Now()))
}

// Update - PATCH /profile/me: меняет присланные поля, каждый вызов - новая версия анкеты
func (h *ProfileHandler) Update(w http.ResponseWriter, r *http.Request, userID int64) {
	var req dto.UpdateProfileRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch, errs := req.ToPatch()
	if len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, errs)
		return
	}

	profile, err := h.svc.UpdateProfile(r.Context(), userID, patch)
	if err != nil {
		writeServiceError(r.Context(), w, "update profile", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewProfileResponse(profile, time.Now()))
}

// AddPhoto - POST /profile/me/photos: одно фото в части photo, добавляется в конец
func (h *ProfileHandler) AddPhoto(w http.ResponseWriter, r *http.Request, userID int64) {
	upload, ok := readPhotoUpload(w, r)
	if !ok {
		return
	}
	policy, limit := validate.DefaultPhotoPolicy(), int64(model.MaxPhotos)
	if h.photos != nil {
		var err error
		policy, limit, err = h.photos.PhotoSettings(r.Context())
		if err != nil {
			writeOnlineConfError(r.Context(), w, "get photo settings", err)
			return
		}
	}
	if msg, ok := checkPhotoPolicy(upload.Data, policy); !ok {
		writeError(r.Context(), w, http.StatusBadRequest, codePhotoPolicy, msg, nil)
		return
	}

	photos, err := h.svc.AddPhoto(r.Context(), userID, upload)
	if errors.Is(err, model.ErrPhotoLimit) {
		writeError(r.Context(), w, http.StatusConflict, codePhotoLimit, fmt.Sprintf("Можно загрузить не больше %d %s", limit, photoWord(limit)), nil)
		return
	}
	if err != nil {
		writeServiceError(r.Context(), w, "add photo", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusCreated, dto.NewPhotosResponse(photos))
}

// DeletePhoto - DELETE /profile/me/photos/{photo_id}: следующие фото сдвигаются на его место
func (h *ProfileHandler) DeletePhoto(w http.ResponseWriter, r *http.Request, userID int64) {
	photoID, err := strconv.ParseInt(mux.Vars(r)["photo_id"], 10, 64)
	if err != nil || photoID <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Некорректный photo_id", nil)
		return
	}

	photos, err := h.svc.DeletePhoto(r.Context(), userID, photoID)
	if err != nil {
		writeServiceError(r.Context(), w, "delete photo", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewPhotosResponse(photos))
}

// ReorderPhotos - PUT /profile/me/photos/order: задаёт порядок всех фото, первое становится главным
func (h *ProfileHandler) ReorderPhotos(w http.ResponseWriter, r *http.Request, userID int64) {
	var req dto.ReorderPhotosRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, errs)
		return
	}

	photos, err := h.svc.ReorderPhotos(r.Context(), userID, req.PhotoIDs)
	if err != nil {
		writeServiceError(r.Context(), w, "reorder photos", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewPhotosResponse(photos))
}

func photoWord(n int64) string {
	if n%10 == 1 && n%100 != 11 {
		return "фотографии"
	}
	return "фотографий"
}

// readPhotoUpload читает один файл из части photo; при ошибке сам отвечает клиенту
func readPhotoUpload(w http.ResponseWriter, r *http.Request) (model.PhotoUpload, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, photoUploadMaxBody)
	if err := r.ParseMultipartForm(photoUploadMaxMemory); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(r.Context(), w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "Слишком большой запрос", nil)
			return model.PhotoUpload{}, false
		}
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Ожидается multipart/form-data", nil)
		return model.PhotoUpload{}, false
	}
	defer func() {
		if err := r.MultipartForm.RemoveAll(); err != nil {
			slog.ErrorContext(r.Context(), "remove photo upload files", "error", err)
		}
	}()

	files := r.MultipartForm.File["photo"]
	if len(files) != 1 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData,
			map[string]string{"photo": "нужно передать ровно один файл"})
		return model.PhotoUpload{}, false
	}

	f, err := files[0].Open()
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData,
			map[string]string{"photo": validate.ErrPhotoFormat.Error()})
		return model.PhotoUpload{}, false
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, validate.PhotoMaxSize+1))
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData,
			map[string]string{"photo": validate.ErrPhotoFormat.Error()})
		return model.PhotoUpload{}, false
	}

	upload := model.PhotoUpload{Data: data, Ext: validate.PhotoExt(data)}
	if err := validate.ValidatePhoto(upload); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"photo": err.Error()})
		return model.PhotoUpload{}, false
	}
	return upload, true
}
