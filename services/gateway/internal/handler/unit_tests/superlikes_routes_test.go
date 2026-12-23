package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"
	"github.com/gorilla/mux"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type superlikesReadService struct {
	quantity          int
	userID, paymentID int64
	payment           *model.SuperlikesPaymentResult
	err               error
}

func (s *superlikesReadService) CalculatePrice(_ context.Context, quantity int) (*model.SuperlikesPrice, error) {

	s.quantity = quantity
	return &model.SuperlikesPrice{Quantity: quantity, UnitPrice: "50.00", Amount: model.Money{Value: fmt.Sprintf("%d.00", quantity*50), Currency: "RUB"}}, s.err
}

func (s *superlikesReadService) GetPayment(_ context.Context, userID, paymentID int64) (*model.SuperlikesPaymentResult, error) {

	s.userID, s.paymentID = userID, paymentID
	return s.payment, s.err
}

func (s *superlikesReadService) GetBalance(context.Context, int64) (*model.SuperlikesBalance, error) {
	panic("unexpected GetBalance")
}

func (s *superlikesReadService) CreatePayment(context.Context, int64, model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {
	panic("unexpected CreatePayment")
}

func TestSuperlikesPriceHTTP(t *testing.T) {

	for _, query := range []string{"quantity=3", "", "quantity=0", "quantity=101", "quantity=abc", "quantity=1&quantity=2"} {

		t.Run(query, func(t *testing.T) {

			svc := &superlikesReadService{}
			h := handler.NewSuperlikesHandler(svc)
			response := httptest.NewRecorder()
			h.GetPrice(response, httptest.NewRequest(http.MethodGet, "/api/v1/superlikes/price?"+query, nil), 42)

			if query != "quantity=3" {

				if response.Code != 400 || svc.quantity != 0 {
					t.Fatalf("invalid quantity accepted: %d %s", response.Code, response.Body.String())
				}

				return
			}

			var body struct {
				Quantity  int    `json:"quantity"`
				UnitPrice string `json:"unit_price"`
				Amount    struct {
					Value    string `json:"value"`
					Currency string `json:"currency"`
				} `json:"amount"`
			}

			if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &body) != nil || body.Quantity != 3 || body.UnitPrice != "50.00" || body.Amount.Value != "150.00" || body.Amount.Currency != "RUB" {
				t.Fatalf("incorrect price: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestSuperlikesGetPaymentHTTP(t *testing.T) {

	missing, err := status.New(codes.NotFound, "not found").WithDetails(&errdetails.ErrorInfo{Domain: "matching", Reason: "PAYMENT_NOT_FOUND"})

	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, id string
		err      error
		want     int
	}{
		{name: "own purchase", id: "501", want: 200},
		{name: "unknown or foreign purchase", id: "501", err: missing.Err(), want: 404},
		{name: "invalid ID", id: "abc", want: 400},
		{name: "zero ID", id: "0", want: 400},
		{name: "overflow", id: "9223372036854775808", want: 400},
	} {

		t.Run(tc.name, func(t *testing.T) {

			svc := &superlikesReadService{payment: &model.SuperlikesPaymentResult{PaymentID: 501, Status: model.PaymentStatusSucceeded, Credited: true,
				Quantity: 3, Amount: model.Money{Value: "150.00", Currency: "RUB"}, Balance: model.SuperlikesBalance{Balance: 8, Version: 13}}, err: tc.err}
			h := handler.NewSuperlikesHandler(svc)
			router := mux.NewRouter()
			router.HandleFunc("/api/v1/superlikes/payments/{payment_id}", func(w http.ResponseWriter, r *http.Request) { h.GetPayment(w, r, 42) }).Methods(http.MethodGet)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/superlikes/payments/"+tc.id+"?user_id=99", nil))

			if response.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}

			if tc.want != 400 && (svc.userID != 42 || svc.paymentID != 501) {
				t.Fatalf("incorrect payment lookup: user %d, payment %d", svc.userID, svc.paymentID)
			}
		})
	}
}
