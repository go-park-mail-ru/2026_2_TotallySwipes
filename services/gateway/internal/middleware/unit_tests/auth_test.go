package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
)

type accessCheckFunc func(context.Context, int64, string) error

func (f accessCheckFunc) CheckAccess(ctx context.Context, userID int64, sessionID string) error {
	return f(ctx, userID, sessionID)
}

func TestAuthAccessCheck(t *testing.T) {

	issuer := auth.NewJWTIssuer("secret", time.Hour)
	token, _, err := issuer.Issue(42, "session")

	if err != nil {
		t.Fatal(err)
	}

	expiredIssuer := auth.NewJWTIssuer("secret", -time.Hour)
	expired, _, err := expiredIssuer.Issue(42, "session")

	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, token, code string
		err               error
		status, calls     int
	}{
		{name: "active", token: token, status: 204, calls: 1},
		{name: "blocked", token: token, err: model.ErrAccountBlocked, status: 403, code: "ACCOUNT_BLOCKED", calls: 1},
		{name: "revoked", token: token, err: model.ErrSessionRevoked, status: 401, code: "SESSION_REVOKED", calls: 1},
		{name: "unavailable", token: token, err: errors.New("database error"), status: 503, code: "AUTH_UNAVAILABLE", calls: 1},
		{name: "expired", token: expired, status: 401, code: "ACCESS_TOKEN_EXPIRED"},
		{name: "invalid token", token: "invalid", status: 401, code: "UNAUTHORIZED"},
		{name: "missing", status: 401, code: "UNAUTHORIZED"},
	} {
		t.Run(tc.name, func(t *testing.T) {

			calls, handlerCalls := 0, 0
			checker := accessCheckFunc(func(_ context.Context, userID int64, sessionID string) error {
				calls++

				if userID != 42 || sessionID != "session" {
					t.Fatalf("wrong user/session: %d %s", userID, sessionID)
				}

				return tc.err
			})
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handlerCalls++
				userID, ok := middleware.UserIDFromContext(r.Context())
				sessionID, sessionOK := middleware.SessionIDFromContext(r.Context())

				if !ok || !sessionOK || userID != 42 || sessionID != "session" || middleware.AccessExpiresAtFromContext(r.Context()).IsZero() {
					t.Fatal("missing access context")
				}

				w.WriteHeader(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/api/v1/chats", nil)

			if tc.token != "" {
				request.AddCookie(&http.Cookie{Name: "access_token", Value: tc.token})
			}

			response := httptest.NewRecorder()
			middleware.Auth(issuer, checker)(next).ServeHTTP(response, request)

			if response.Code != tc.status || calls != tc.calls || (handlerCalls > 0) != (tc.status == 204) {
				t.Fatalf("status=%d calls=%d handler=%d body=%s", response.Code, calls, handlerCalls, response.Body.String())
			}

			if tc.code != "" {

				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}

				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Error.Code != tc.code {
					t.Fatalf("wrong error: body=%s err=%v", response.Body.String(), err)
				}
			}
		})
	}
}

func TestOptionalAuthChecksAuthenticatedUser(t *testing.T) {

	issuer := auth.NewJWTIssuer("secret", time.Hour)
	token, _, _ := issuer.Issue(42, "session")
	checker := accessCheckFunc(func(context.Context, int64, string) error { return model.ErrAccountBlocked })
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	for _, authenticated := range []bool{false, true} {

		request := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
		wantStatus := http.StatusNoContent

		if authenticated {
			request.AddCookie(&http.Cookie{Name: "access_token", Value: token})
			wantStatus = http.StatusForbidden
		}

		response := httptest.NewRecorder()
		middleware.OptionalAuth(issuer, checker)(next).ServeHTTP(response, request)

		if response.Code != wantStatus {
			t.Fatalf("authenticated=%v status=%d", authenticated, response.Code)
		}
	}
}
