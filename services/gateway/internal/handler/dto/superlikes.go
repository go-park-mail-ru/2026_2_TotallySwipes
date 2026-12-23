package dto

import (
	"dating-app/services/gateway/internal/model"
	"net/url"
	"strconv"
)

const maxSuperlikesQuantity = 100

type SuperlikesPriceQuery struct {
	Quantity int
}

//easyjson:json
type CreateSuperlikesPaymentRequest struct {
	Quantity int `json:"quantity"`
}

func (r CreateSuperlikesPaymentRequest) Validate() map[string]string {

	if r.Quantity < 1 || r.Quantity > maxSuperlikesQuantity {
		return map[string]string{"quantity": "Количество суперлайков должно быть от 1 до 100"}
	}

	return nil
}

//easyjson:json
type MoneyResponse struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

//easyjson:json
type SuperlikesBalanceResponse struct {
	Balance int64 `json:"balance"`
	Version int64 `json:"version"`
}

func NewSuperlikesBalance(balance *model.SuperlikesBalance) SuperlikesBalanceResponse {

	return SuperlikesBalanceResponse{Balance: balance.Balance, Version: balance.Version}
}

//easyjson:json
type SuperlikesPriceResponse struct {
	Quantity  int           `json:"quantity"`
	UnitPrice string        `json:"unit_price"`
	Amount    MoneyResponse `json:"amount"`
}

//easyjson:json
type SuperlikesPaymentResponse struct {
	PaymentID       int64         `json:"payment_id"`
	Status          string        `json:"status"`
	Quantity        int           `json:"quantity"`
	Amount          MoneyResponse `json:"amount"`
	ConfirmationURL *string       `json:"confirmation_url"`
	Credited        bool          `json:"credited"`
	Balance         int64         `json:"balance"`
	BalanceVersion  int64         `json:"balance_version"`
}

func NewSuperlikesPayment(payment *model.SuperlikesPaymentResult) SuperlikesPaymentResponse {

	return SuperlikesPaymentResponse{
		PaymentID:       payment.PaymentID,
		Status:          string(payment.Status),
		Quantity:        payment.Quantity,
		Amount:          MoneyResponse{Value: payment.Amount.Value, Currency: payment.Amount.Currency},
		ConfirmationURL: payment.ConfirmationURL,
		Credited:        payment.Credited,
		Balance:         payment.Balance.Balance,
		BalanceVersion:  payment.Balance.Version,
	}
}

func ParseSuperlikesPriceQuery(q url.Values) (SuperlikesPriceQuery, map[string]string) {

	fields := make(map[string]string)
	value, exists := singleParam(q, "quantity", fields)
	query := SuperlikesPriceQuery{}

	if !exists {

		if len(fields) == 0 {
			fields["quantity"] = "Укажите количество суперлайков"
		}

		return query, fields
	}

	quantity, err := strconv.Atoi(value)

	if err != nil || quantity < 1 || quantity > maxSuperlikesQuantity {
		fields["quantity"] = "Количество суперлайков должно быть целым числом от 1 до 100"
		return query, fields
	}

	query.Quantity = quantity
	return query, fields
}

func NewSuperlikesPrice(price *model.SuperlikesPrice) SuperlikesPriceResponse {

	return SuperlikesPriceResponse{Quantity: price.Quantity, UnitPrice: price.UnitPrice,
		Amount: MoneyResponse{Value: price.Amount.Value, Currency: price.Amount.Currency}}
}
