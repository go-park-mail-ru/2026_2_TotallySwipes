package handler

import (
	"context"
	"dating-app/gateway/internal/handler/dto"
	"dating-app/gateway/internal/model"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReportService interface {
	CreateReport(ctx context.Context, userID int64, in model.ReportInput) error
}

type ReportHandler struct {
	svc ReportService
}

func NewReportHandler(svc ReportService) *ReportHandler {
	return &ReportHandler{svc: svc}
}

// Create сохраняет жалобу; автор определяется по текущей сессии.
func (h *ReportHandler) Create(w http.ResponseWriter, r *http.Request, userID int64) {

	var req dto.ReportRequest

	if !decodeJSON(w, r, &req) {
		return
	}

	if errs := req.Validate(userID); len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, errs)
		return
	}

	err := h.svc.CreateReport(r.Context(), userID, model.ReportInput{
		TargetUserID: req.TargetUserID,
		Text:         req.Text,
	})

	if err != nil {

		switch status.Code(err) {

		case codes.InvalidArgument:
			writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, nil)

		case codes.NotFound:
			writeError(r.Context(), w, http.StatusNotFound, "USER_NOT_FOUND", "Пользователь не найден", nil)

		case codes.Unauthenticated:
			writeError(r.Context(), w, http.StatusUnauthorized, codeUnauthorized, msgUnauthorized, nil)

		default:
			writeServiceError(r.Context(), w, "create report", err)
		}

		return
	}

	w.WriteHeader(http.StatusCreated)
}
