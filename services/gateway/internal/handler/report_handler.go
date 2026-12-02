package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"fmt"
	"github.com/gorilla/mux"
	"net/http"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReportService interface {
	ReviewReport(ctx context.Context, userID, reportID int64, command model.ReportReviewInput) (*model.Report, error)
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
		Reason:       req.Reason,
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

func (h *ReportHandler) Review(w http.ResponseWriter, r *http.Request, userID int64) {

	reportID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)

	if err != nil || reportID <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, map[string]string{"id": "Некорректный ID жалобы"})
		return
	}

	var req dto.ReviewReportRequest

	if !decodeJSON(w, r, &req) {
		return
	}

	if fields := req.Validate(); len(fields) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, fields)
		return
	}

	report, err := h.svc.ReviewReport(r.Context(), userID, reportID, model.ReportReviewInput{Status: req.Status, BlockUser: req.BlockUser, Comment: req.Comment})

	if err != nil {

		switch status.Code(err) {
		case codes.InvalidArgument:
			writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, nil)
		case codes.PermissionDenied:
			writeError(r.Context(), w, http.StatusForbidden, "ADMIN_ACCESS_DENIED", "Требуются права администратора", nil)
		case codes.Unauthenticated:
			writeError(r.Context(), w, http.StatusUnauthorized, codeUnauthorized, msgUnauthorized, nil)
		case codes.NotFound:
			writeError(r.Context(), w, http.StatusNotFound, "REPORT_NOT_FOUND", "Жалоба не найдена", nil)
		case codes.AlreadyExists:
			writeError(r.Context(), w, http.StatusConflict, "REPORT_ALREADY_REVIEWED", "Жалоба уже рассмотрена", nil)
		case codes.Unavailable:
			writeError(r.Context(), w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Не удалось выполнить блокировку аккаунта. Повторите запрос позже", nil)
		default:
			writeServiceError(r.Context(), w, "review report", err)
		}

		return
	}

	if report == nil {
		writeServiceError(r.Context(), w, "review report", fmt.Errorf("missing reviewed report"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewReport(*report))
}
