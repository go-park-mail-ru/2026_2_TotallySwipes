package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"net/http"
)

type SwipeService interface {
	Swipe(ctx context.Context, swipe *model.Swipe) error
}

type SwipeHandler struct {
	svc SwipeService
}

func NewSwipeHandler(svc SwipeService) *SwipeHandler {
	return &SwipeHandler{svc: svc}
}

// Swipe - POST /feed/swipe: сохраняет реакцию на анкету и создаёт мэтч при взаимной симпатии
func (h *SwipeHandler) Swipe(w http.ResponseWriter, r *http.Request, userID int64) {

	var req dto.SwipeActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if errs := req.Validate(); len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, errs)
		return
	}

	swipe := &model.Swipe{TargetID: req.TargetID, AuthorID: userID, Action: model.SwipeAction(req.Action)}

	err := h.svc.Swipe(r.Context(), swipe)

	if err != nil {
		writeServiceError(r.Context(), w, "swipe", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
