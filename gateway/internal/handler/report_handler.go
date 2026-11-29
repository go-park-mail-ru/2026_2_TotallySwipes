package handler

import (
	"context"
	"dating-app/gateway/internal/handler/dto"
	"dating-app/gateway/internal/model"
	"fmt"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReportService interface {
	CreateReport(ctx context.Context, userID int64, in model.ReportInput) error
	GetReports(ctx context.Context, userID int64, query model.ReportsQuery) (*model.ReportPage, error)
}

type ReportHandler struct {
	svc ReportService
}

func NewReportHandler(svc ReportService) *ReportHandler {
	return &ReportHandler{svc: svc}
}

func (h *ReportHandler) List(w http.ResponseWriter, r *http.Request, userID int64) {

	query, errs := dto.ParseReportsQuery(r.URL.Query())

	if len(errs) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Некорректные параметры списка жалоб", errs)
		return
	}

	page, err := h.svc.GetReports(r.Context(), userID, query)

	if err != nil {

		switch status.Code(err) {

		case codes.PermissionDenied:
			writeError(r.Context(), w, http.StatusForbidden, "ADMIN_ACCESS_DENIED", "Требуются права администратора", nil)

		case codes.InvalidArgument:
			writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Некорректные параметры списка жалоб", nil)

		case codes.Unauthenticated:
			writeError(r.Context(), w, http.StatusUnauthorized, codeUnauthorized, msgUnauthorized, nil)

		default:
			writeServiceError(r.Context(), w, "get reports", err)
		}

		return
	}

	if page == nil {
		writeServiceError(r.Context(), w, "get reports", fmt.Errorf("missing report page"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewReportPage(page))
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
