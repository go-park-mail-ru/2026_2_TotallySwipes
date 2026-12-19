package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
	"fmt"
	"net/http"
)

type SwipeService interface {
	Swipe(ctx context.Context, swipe *model.Swipe) (*model.SwipeResult, error)
}

type SwipeHandler struct {
	svc SwipeService
}

func NewSwipeHandler(svc SwipeService) *SwipeHandler {
	return &SwipeHandler{svc: svc}
}

// Swipe сохраняет реакцию, а для суперлайка списывает баланс и создаёт мэтч без взаимности.
func (h *SwipeHandler) Swipe(w http.ResponseWriter, r *http.Request, userID int64) {

	key, ok := middleware.IdempotencyKeyFromContext(r.Context())

	if !ok {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData,
			map[string]string{"Idempotency-Key": "Передайте Idempotency-Key с UUID операции"})
		return
	}

	var req dto.SwipeActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if errs := req.Validate(); len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, errs)
		return
	}

	swipe := &model.Swipe{TargetID: req.TargetID, AuthorID: userID, Action: model.SwipeAction(req.Action), IdempotencyKey: key}

	result, err := h.svc.Swipe(r.Context(), swipe)

	if err != nil {
		writeServiceError(r.Context(), w, "swipe", err)
		return
	}

	if result == nil {
		writeServiceError(r.Context(), w, "swipe", fmt.Errorf("missing swipe result"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewSwipeResult(result))
}
