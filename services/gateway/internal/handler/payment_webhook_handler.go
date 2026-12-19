package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PaymentNotificationService interface {
	HandlePaymentNotification(ctx context.Context, notification model.PaymentNotification) error
}

type PaymentWebhookHandler struct {
	svc PaymentNotificationService
}

func NewPaymentWebhookHandler(svc PaymentNotificationService) *PaymentWebhookHandler {

	return &PaymentWebhookHandler{svc: svc}
}

func (h *PaymentWebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if err != nil || mediaType != "application/json" {
		writeInvalidPaymentNotification(r.Context(), w)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	decoder := json.NewDecoder(r.Body)
	var request dto.PaymentNotificationRequest

	if err := decoder.Decode(&request); err != nil || !request.Valid() {
		writeInvalidPaymentNotification(r.Context(), w)
		return
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeInvalidPaymentNotification(r.Context(), w)
		return
	}

	if h.svc == nil {
		writeError(r.Context(), w, http.StatusServiceUnavailable, "SUPERLIKES_UNAVAILABLE", "Операция временно недоступна", nil)
		return
	}

	if err := h.svc.HandlePaymentNotification(r.Context(), request.ToModel()); err != nil {

		if status.Code(err) == codes.InvalidArgument {
			writeInvalidPaymentNotification(r.Context(), w)
			return
		}

		slog.ErrorContext(r.Context(), "handle payment notification", "error", err)
		writeError(r.Context(), w, http.StatusServiceUnavailable, "SUPERLIKES_UNAVAILABLE", "Операция временно недоступна", nil)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func writeInvalidPaymentNotification(ctx context.Context, w http.ResponseWriter) {

	writeError(ctx, w, http.StatusBadRequest, "INVALID_PAYMENT_NOTIFICATION", "Некорректное уведомление о платеже", nil)
}
