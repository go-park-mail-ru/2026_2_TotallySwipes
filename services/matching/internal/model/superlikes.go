package model

import (
	"strings"
	"time"
)

type PaymentStatus string

const (
	PaymentEventSucceeded = "payment.succeeded"
	PaymentEventCanceled  = "payment.canceled"
)

type PaymentNotification struct {
	Event             string
	ProviderPaymentID string
	Status            PaymentStatus
}

func (n PaymentNotification) Validate() error {

	if strings.TrimSpace(n.ProviderPaymentID) == "" {
		return ErrInvalidPaymentNotification
	}

	if n.Event == PaymentEventSucceeded && n.Status == PaymentStatusSucceeded ||
		n.Event == PaymentEventCanceled && n.Status == PaymentStatusCanceled {
		return nil
	}

	return ErrInvalidPaymentNotification
}

const (
	PaymentStatusCreating  PaymentStatus = "creating"
	PaymentStatusPending   PaymentStatus = "pending"
	PaymentStatusSucceeded PaymentStatus = "succeeded"
	PaymentStatusCanceled  PaymentStatus = "canceled"
)

type Money struct {
	Value    string
	Currency string
}

type SuperlikesBalance struct {
	Balance int64
	Version int64
}

type SuperlikesPrice struct {
	Quantity  int
	UnitPrice string
	Amount    Money
}

type CreateSuperlikesPaymentInput struct {
	Quantity       int
	IdempotencyKey string
}

type ProviderPaymentInput struct {
	PaymentID      int64
	Amount         Money
	IdempotencyKey string
	ReturnURL      string
	Description    string
}

type ProviderPayment struct {
	ID              string
	Status          PaymentStatus
	Amount          Money
	ConfirmationURL *string
	Test            bool
	Paid            bool
	LocalPaymentID  int64
}

type SuperlikesPaymentResult struct {
	PaymentID       int64
	Status          PaymentStatus
	Quantity        int
	Amount          Money
	ConfirmationURL *string
	Credited        bool
	Balance         SuperlikesBalance
}

type NewSuperlikesPayment struct {
	UserID                 int64
	Quantity               int
	Amount                 Money
	IdempotencyKey         string
	ProviderIdempotencyKey string
	ReturnURL              string
}

type StoredSuperlikesPayment struct {
	Payment                SuperlikesPaymentResult
	ProviderPaymentID      *string
	ProviderIdempotencyKey string
	ReturnURL              string
	CreatedAt              time.Time
}
