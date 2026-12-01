package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
	"net/http"
)

type ClientSettingsSource interface {
	ClientSettings(ctx context.Context, userID int64) (model.ClientSettings, error)
}

type ClientConfigHandler struct {
	settings ClientSettingsSource
}

func NewClientConfigHandler(settings ClientSettingsSource) *ClientConfigHandler {
	return &ClientConfigHandler{settings: settings}
}

// Get - GET /config: client_visible настройки из кеша, флаги вычислены для пользователя (гостю false)
func (h *ClientConfigHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserIDFromContext(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	settings, err := h.settings.ClientSettings(r.Context(), userID)
	if err != nil {
		writeOnlineConfError(r.Context(), w, "get client settings", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, dto.NewOCClientConfig(settings))
}
