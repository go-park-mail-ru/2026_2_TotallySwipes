package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
)

type balanceTestService struct {
	balance *model.SuperlikesBalance
	err     error
	userID  int64
	calls   int
}

func (s *balanceTestService) GetBalance(_ context.Context, userID int64) (*model.SuperlikesBalance, error) {

	s.calls++
	s.userID = userID
	return s.balance, s.err
}

func (s *balanceTestService) CreatePayment(context.Context, int64, model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {

	panic("unexpected CreatePayment call")
}

type balanceAccessChecker struct{}

func (balanceAccessChecker) CheckAccess(context.Context, int64, string) error {

	return nil
}

func TestSuperlikesBalanceHTTP(t *testing.T) {

	issuer := auth.NewJWTIssuer("test-secret", time.Hour)
	token, _, err := issuer.Issue(42, "session")

	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name      string
		balance   *model.SuperlikesBalance
		err       error
		anonymous bool
		status    int
	}{
		{name: "existing", balance: &model.SuperlikesBalance{Balance: 5, Version: 12}, status: http.StatusOK},
		{name: "zero", balance: &model.SuperlikesBalance{}, status: http.StatusOK},
		{name: "unavailable", err: model.ErrSuperlikesUnavailable, status: http.StatusServiceUnavailable},
		{name: "wrapped unavailable", err: fmt.Errorf("balance request: %w", model.ErrSuperlikesUnavailable), status: http.StatusServiceUnavailable},
		{name: "missing result", status: http.StatusInternalServerError},
		{name: "unauthorized", anonymous: true, status: http.StatusUnauthorized},
	} {

		t.Run(tc.name, func(t *testing.T) {

			svc := &balanceTestService{balance: tc.balance, err: tc.err}
			h := handler.NewSuperlikesHandler(svc)
			endpoint := middleware.CSRF(middleware.Auth(issuer, balanceAccessChecker{})(handler.WithUser(h.GetBalance)))
			request := httptest.NewRequest(http.MethodGet, "/api/v1/superlikes/me?user_id=99", nil)

			if !tc.anonymous {
				request.AddCookie(&http.Cookie{Name: "access_token", Value: token})
			}

			response := httptest.NewRecorder()
			endpoint.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Fatalf("got %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}

			if tc.anonymous {

				if svc.calls != 0 {
					t.Fatal("anonymous request reached service")
				}

				return
			}

			if svc.calls != 1 || svc.userID != 42 {
				t.Fatalf("incorrect user: calls %d, user %d", svc.calls, svc.userID)
			}

			if tc.status == http.StatusOK {

				var body map[string]int64

				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body) != 2 ||
					body["balance"] != tc.balance.Balance || body["version"] != tc.balance.Version {
					t.Fatalf("unexpected response: %s", response.Body.String())
				}
			}
		})
	}
}

func (s *balanceTestService) CalculatePrice(context.Context, int) (*model.SuperlikesPrice, error) {
	panic("unexpected CalculatePrice call")
}

func (s *balanceTestService) GetPayment(context.Context, int64, int64) (*model.SuperlikesPaymentResult, error) {
	panic("unexpected GetPayment call")
}
