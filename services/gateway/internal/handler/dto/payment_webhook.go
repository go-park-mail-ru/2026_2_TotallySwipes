package dto

import (
	"strings"

	"dating-app/services/gateway/internal/model"
)

//easyjson:json
type PaymentNotificationRequest struct {
	Type   string                     `json:"type"`
	Event  string                     `json:"event"`
	Object *PaymentNotificationObject `json:"object"`
}

//easyjson:json
type PaymentNotificationObject struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (r PaymentNotificationRequest) Valid() bool {

	if r.Type != "notification" || r.Object == nil || strings.TrimSpace(r.Object.ID) == "" {
		return false
	}

	return r.Event == model.PaymentEventSucceeded && r.Object.Status == string(model.PaymentStatusSucceeded) ||
		r.Event == model.PaymentEventCanceled && r.Object.Status == string(model.PaymentStatusCanceled)
}

func (r PaymentNotificationRequest) ToModel() model.PaymentNotification {

	return model.PaymentNotification{
		Event:             r.Event,
		ProviderPaymentID: r.Object.ID,
		Status:            model.PaymentStatus(r.Object.Status),
	}
}
