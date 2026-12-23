package handler

import (
	"context"
	"fmt"
	"github.com/gorilla/mux"
	"net/http"
	"strconv"

	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
)

type SuperlikesService interface {
	CalculatePrice(ctx context.Context, quantity int) (*model.SuperlikesPrice, error)
	GetPayment(ctx context.Context, userID, paymentID int64) (*model.SuperlikesPaymentResult, error)
	GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error)
	CreatePayment(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error)
}

type SuperlikesHandler struct {
	svc SuperlikesService
}

func NewSuperlikesHandler(svc SuperlikesService) *SuperlikesHandler {

	return &SuperlikesHandler{svc: svc}
}

func (h *SuperlikesHandler) GetBalance(w http.ResponseWriter, r *http.Request, userID int64) {

	balance, err := h.svc.GetBalance(r.Context(), userID)

	if err != nil {
		writeServiceError(r.Context(), w, "get superlikes balance", err)
		return
	}

	if balance == nil {
		writeServiceError(r.Context(), w, "get superlikes balance", fmt.Errorf("missing superlikes balance"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewSuperlikesBalance(balance))
}

func (h *SuperlikesHandler) CreatePayment(w http.ResponseWriter, r *http.Request, userID int64) {

	key, ok := middleware.IdempotencyKeyFromContext(r.Context())

	if !ok {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Проверьте поля запроса",
			map[string]string{"Idempotency-Key": "Передайте Idempotency-Key с UUID операции"})
		return
	}

	var request dto.CreateSuperlikesPaymentRequest

	if !decodeJSON(w, r, &request) {
		return
	}

	if fields := request.Validate(); len(fields) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, fields)
		return
	}

	payment, created, err := h.svc.CreatePayment(r.Context(), userID, model.CreateSuperlikesPaymentInput{
		Quantity:       request.Quantity,
		IdempotencyKey: key,
	})

	if err != nil {
		writeServiceError(r.Context(), w, "create superlikes payment", err)
		return
	}

	if payment == nil {
		writeServiceError(r.Context(), w, "create superlikes payment", fmt.Errorf("missing payment result"))
		return
	}

	status := http.StatusOK

	if payment.Status == model.PaymentStatusCreating {
		status = http.StatusAccepted
	} else if created {
		status = http.StatusCreated
	}

	writeJSON(r.Context(), w, status, dto.NewSuperlikesPayment(payment))
}

func (h *SuperlikesHandler) GetPrice(w http.ResponseWriter, r *http.Request, userID int64) {

	query, fields := dto.ParseSuperlikesPriceQuery(r.URL.Query())

	if len(fields) > 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData, fields)
		return
	}

	price, err := h.svc.CalculatePrice(r.Context(), query.Quantity)

	if err != nil {
		writeServiceError(r.Context(), w, "calculate superlikes price", err)
		return
	}

	if price == nil {
		writeServiceError(r.Context(), w, "calculate superlikes price", fmt.Errorf("missing superlikes price"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewSuperlikesPrice(price))
}

func (h *SuperlikesHandler) GetPayment(w http.ResponseWriter, r *http.Request, userID int64) {

	paymentID, err := strconv.ParseInt(mux.Vars(r)["payment_id"], 10, 64)

	if err != nil || paymentID <= 0 {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, msgInvalidData,
			map[string]string{"payment_id": "Идентификатор покупки должен быть положительным целым числом"})
		return
	}

	payment, err := h.svc.GetPayment(r.Context(), userID, paymentID)

	if err != nil {
		writeServiceError(r.Context(), w, "get superlikes payment", err)
		return
	}

	if payment == nil {
		writeServiceError(r.Context(), w, "get superlikes payment", fmt.Errorf("missing payment result"))
		return
	}

	writeJSON(r.Context(), w, http.StatusOK, dto.NewSuperlikesPayment(payment))
}
