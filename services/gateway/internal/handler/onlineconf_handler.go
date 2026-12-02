package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

const (
	maxHistoryLimit = 100

	msgFeatureNotSupported = "регламенты раскатки пока не поддерживаются"
	msgVersionRequired     = "нужна текущая версия настройки"
)

type OnlineConfService interface {
	Me(ctx context.Context, userID int64) (bool, model.UserRef, error)
	ListSettings(ctx context.Context, userID int64, filter model.SettingsFilter) ([]model.Setting, error)
	GetSetting(ctx context.Context, userID, id int64) (*model.SettingDetails, error)
	CreateSetting(ctx context.Context, userID int64, setting model.NewSetting) (*model.Setting, error)
	UpdateSetting(ctx context.Context, userID, id int64, update model.SettingUpdate) (*model.Setting, error)
	DeleteSetting(ctx context.Context, userID, id int64, version int32) error
	Evaluate(ctx context.Context, userID, id, targetID int64) (*model.SettingEvaluation, error)
	SetOverride(ctx context.Context, userID, id, targetID int64, email string, enabled bool) (*model.SettingOverride, error)
	DeleteOverride(ctx context.Context, userID, id, targetID int64) error
	History(ctx context.Context, userID int64, query model.SettingHistoryQuery) (*model.SettingHistoryPage, error)
	RevertHistory(ctx context.Context, userID, historyID int64, version int32) (*model.Setting, error)
	ListAdmins(ctx context.Context, userID int64) ([]model.SettingsAdmin, error)
	AddAdmin(ctx context.Context, userID int64, email string) (*model.SettingsAdmin, error)
	RemoveAdmin(ctx context.Context, userID, targetID int64) error
}

// OnlineConfHandler - ручки /admin/*, права проверяют RequireAdmin и сам onlineconf
type OnlineConfHandler struct {
	svc OnlineConfService
}

func NewOnlineConfHandler(svc OnlineConfService) *OnlineConfHandler {
	return &OnlineConfHandler{svc: svc}
}

var onlineConfScopes = []dto.OCScope{
	{Scope: "frontend", Title: "Продуктовый фронт"},
	{Scope: "gateway", Title: "Gateway"},
	{Scope: "auth", Title: "Auth"},
	{Scope: "profile", Title: "Profile"},
	{Scope: "matching", Title: "Matching"},
	{Scope: "chat", Title: "Chat"},
}

// Me - GET /admin/me
func (h *OnlineConfHandler) Me(w http.ResponseWriter, r *http.Request, userID int64) {
	// /admin/me идёт без RequireAdmin, заголовок ставим сами
	w.Header().Set("Cache-Control", "no-store")
	isAdmin, user, err := h.svc.Me(r.Context(), userID)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf me", err)
		return
	}
	if !isAdmin {
		writeError(r.Context(), w, http.StatusForbidden, codeForbidden, msgForbidden, nil)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.OCUserRef{UserID: userID, Email: user.Email})
}

// Scopes - GET /admin/scopes
func (h *OnlineConfHandler) Scopes(w http.ResponseWriter, r *http.Request, _ int64) {
	writeJSON(r.Context(), w, http.StatusOK, dto.OCItems[dto.OCScope]{Items: onlineConfScopes})
}

// ListConfigs - GET /admin/configs?scope=&kind=&q=
func (h *OnlineConfHandler) ListConfigs(w http.ResponseWriter, r *http.Request, userID int64) {
	q := r.URL.Query()
	items, err := h.svc.ListSettings(r.Context(), userID, model.SettingsFilter{Scope: q.Get("scope"), Kind: q.Get("kind"), Query: q.Get("q")})
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf list configs", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCConfigs(items))
}

// CreateConfig - POST /admin/configs
func (h *OnlineConfHandler) CreateConfig(w http.ResponseWriter, r *http.Request, userID int64) {
	var req dto.OCConfigCreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.RolloutPolicyID != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"rollout_policy_id": msgFeatureNotSupported})
		return
	}
	created, err := h.svc.CreateSetting(r.Context(), userID, req.ToModel())
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf create config", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusCreated, dto.NewOCConfig(*created))
}

// GetConfig - GET /admin/configs/{config_id}
func (h *OnlineConfHandler) GetConfig(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	details, err := h.svc.GetSetting(r.Context(), userID, id)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf get config", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCConfigDetails(details))
}

// UpdateConfig - PUT /admin/configs/{config_id}
func (h *OnlineConfHandler) UpdateConfig(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	var req dto.OCConfigUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if missing := req.MissingFields(); len(missing) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, missing)
		return
	}
	if req.RolloutPolicyID != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"rollout_policy_id": msgFeatureNotSupported})
		return
	}
	updated, err := h.svc.UpdateSetting(r.Context(), userID, id, req.ToModel())
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf update config", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCConfig(*updated))
}

// DeleteConfig - DELETE /admin/configs/{config_id}?version=
func (h *OnlineConfHandler) DeleteConfig(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	version, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 32)
	if err != nil || version <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"version": msgVersionRequired})
		return
	}
	if err := h.svc.DeleteSetting(r.Context(), userID, id, int32(version)); err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf delete config", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Evaluate - GET /admin/configs/{config_id}/evaluate?user_id=
func (h *OnlineConfHandler) Evaluate(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	raw := r.URL.Query().Get("user_id")
	target, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || target <= 0 || strconv.FormatInt(target, 10) != raw {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"user_id": "ID - положительное целое число"})
		return
	}
	result, err := h.svc.Evaluate(r.Context(), userID, id, target)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf evaluate", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCEvaluateResult(result))
}

// SetOverride - POST /admin/configs/{config_id}/overrides
func (h *OnlineConfHandler) SetOverride(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	var req dto.OCOverrideRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Enabled == nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"enabled": "обязательное поле"})
		return
	}
	override, err := h.svc.SetOverride(r.Context(), userID, id, req.UserID, req.Email, *req.Enabled)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf set override", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCOverride(*override))
}

// DeleteOverride - DELETE /admin/configs/{config_id}/overrides/{user_id}
func (h *OnlineConfHandler) DeleteOverride(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "config_id")
	if !ok {
		return
	}
	target, ok := pathID(w, r, "user_id")
	if !ok {
		return
	}
	if err := h.svc.DeleteOverride(r.Context(), userID, id, target); err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf delete override", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// History - GET /admin/history?config_id=&before_id=&limit=
func (h *OnlineConfHandler) History(w http.ResponseWriter, r *http.Request, userID int64) {
	q := r.URL.Query()
	var query model.SettingHistoryQuery
	for _, p := range []struct {
		name string
		dst  **int64
	}{{"config_id", &query.ConfigID}, {"before_id", &query.BeforeID}} {
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{p.name: "положительное целое число"})
			return
		}
		*p.dst = &v
	}
	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxHistoryLimit {
			writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"limit": "от 1 до 100"})
			return
		}
		query.Limit = int32(v)
	}
	page, err := h.svc.History(r.Context(), userID, query)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf history", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCHistoryPage(page))
}

// RevertHistory - POST /admin/history/{history_id}/revert
func (h *OnlineConfHandler) RevertHistory(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := pathID(w, r, "history_id")
	if !ok {
		return
	}
	var req dto.OCVersionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Version <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"version": msgVersionRequired})
		return
	}
	reverted, err := h.svc.RevertHistory(r.Context(), userID, id, req.Version)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf revert", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCConfig(*reverted))
}

// ListAdmins - GET /admin/admins
func (h *OnlineConfHandler) ListAdmins(w http.ResponseWriter, r *http.Request, userID int64) {
	admins, err := h.svc.ListAdmins(r.Context(), userID)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf list admins", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCAdmins(admins))
}

// AddAdmin - POST /admin/admins
func (h *OnlineConfHandler) AddAdmin(w http.ResponseWriter, r *http.Request, userID int64) {
	var req dto.OCAdminRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	admin, err := h.svc.AddAdmin(r.Context(), userID, req.Email)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf add admin", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusCreated, dto.NewOCAdmin(*admin))
}

// RemoveAdmin - DELETE /admin/admins/{user_id}
func (h *OnlineConfHandler) RemoveAdmin(w http.ResponseWriter, r *http.Request, userID int64) {
	target, ok := pathID(w, r, "user_id")
	if !ok {
		return
	}
	if err := h.svc.RemoveAdmin(r.Context(), userID, target); err != nil {
		writeOnlineConfError(r.Context(), w, "onlineconf remove admin", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(mux.Vars(r)[name], 10, 64)
	if err != nil || v <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{name: "положительное целое число"})
		return 0, false
	}
	return v, true
}
