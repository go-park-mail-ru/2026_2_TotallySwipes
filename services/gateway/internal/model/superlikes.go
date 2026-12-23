package model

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

type SuperlikesPaymentResult struct {
	PaymentID       int64
	Status          PaymentStatus
	Quantity        int
	Amount          Money
	ConfirmationURL *string
	Credited        bool
	Balance         SuperlikesBalance
}
