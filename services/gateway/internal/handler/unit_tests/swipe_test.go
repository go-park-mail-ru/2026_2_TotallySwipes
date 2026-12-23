package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type swipeTestService struct {
	result   *model.SwipeResult
	err      error
	received *model.Swipe
}

func (s *swipeTestService) Swipe(_ context.Context, command *model.Swipe) (*model.SwipeResult, error) {

	s.received = command
	return s.result, s.err
}

func TestSwipeHTTP(t *testing.T) {

	key := "10a981cb-b280-421c-b582-fb9fc67f5171"
	issuer := auth.NewJWTIssuer("secret", time.Hour)
	token, _, err := issuer.Issue(42, "session")

	if err != nil {
		t.Fatal(err)
	}

	st, err := status.New(codes.FailedPrecondition, "insufficient").WithDetails(&errdetails.ErrorInfo{
		Domain: "matching", Reason: "INSUFFICIENT_SUPERLIKES", Metadata: map[string]string{"balance": "0", "balance_version": "13"},
	})

	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		err        error
		missingKey bool
		noMatch    bool
		want       int
	}{
		{name: "success", want: 200},
		{name: "no match", noMatch: true, want: 200},
		{name: "insufficient", err: st.Err(), want: 409},
		{name: "missing key", missingKey: true, want: 400},
	} {

		t.Run(tc.name, func(t *testing.T) {

			result := &model.SwipeResult{TargetID: 8, Action: model.SwipeSuperLike,
				Superlikes: model.SuperlikesBalance{Balance: 4, Version: 13}, Match: &model.SwipeMatch{MatchID: 20, Created: true, Reason: "super_like"}}

			if tc.noMatch {
				result.Match = nil
			}

			svc := &swipeTestService{result: result, err: tc.err}
			h := handler.NewSwipeHandler(svc)
			endpoint := middleware.CSRF(middleware.Auth(issuer, balanceAccessChecker{})(middleware.RequireIdempotencyKey(handler.WithUser(h.Swipe))))
			request := httptest.NewRequest(http.MethodPost, "/api/v1/feed/swipe", strings.NewReader(`{"target_user_id":8,"action":"super_like"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-CSRF-Token", "csrf")
			request.AddCookie(&http.Cookie{Name: "csrf_token", Value: "csrf"})
			request.AddCookie(&http.Cookie{Name: "access_token", Value: token})

			if !tc.missingKey {
				request.Header.Set("Idempotency-Key", key)
			}

			response := httptest.NewRecorder()
			endpoint.ServeHTTP(response, request)

			if response.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}

			if tc.missingKey {

				if svc.received != nil {
					t.Fatal("missing key reached service")
				}

				return
			}

			if svc.received.AuthorID != 42 || svc.received.TargetID != 8 || svc.received.IdempotencyKey != key {
				t.Fatalf("incorrect command: %+v", svc.received)
			}

			var body struct {
				TargetID int64 `json:"target_user_id"`
				Match    *struct {
					Created bool `json:"created"`
				} `json:"match"`
				Superlikes model.SuperlikesBalance `json:"superlikes"`
				Error      struct {
					Code string `json:"code"`
				} `json:"error"`
			}

			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if tc.err != nil {

				if body.Error.Code != "INSUFFICIENT_SUPERLIKES" || body.Superlikes.Balance != 0 || body.Superlikes.Version != 13 {
					t.Fatalf("missing balance in conflict: %s", response.Body.String())
				}

			} else if body.TargetID != 8 || body.Superlikes.Balance != 4 || (body.Match == nil) != tc.noMatch {
				t.Fatalf("invalid swipe response: %s", response.Body.String())
			}
		})
	}
}
