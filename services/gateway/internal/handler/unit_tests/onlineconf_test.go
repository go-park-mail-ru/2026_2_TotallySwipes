package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	. "dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"

	"github.com/gorilla/mux"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeOnlineConf - не реализованные методы паникуют: лишний вызов сразу виден
type fakeOnlineConf struct {
	OnlineConfService
	isAdmin bool
	err     error
	calls   int
}

func (f *fakeOnlineConf) Me(context.Context, int64) (bool, model.UserRef, error) {
	return f.isAdmin, model.UserRef{Email: "admin@example.com"}, nil
}

func (f *fakeOnlineConf) UpdateSetting(context.Context, int64, int64, model.SettingUpdate) (*model.Setting, error) {
	f.calls++
	return &model.Setting{ID: 13}, f.err
}

func (f *fakeOnlineConf) RevertHistory(context.Context, int64, int64, int32) (*model.Setting, error) {
	f.calls++
	return &model.Setting{ID: 13}, f.err
}

func onlineConfRouter(svc OnlineConfService) http.Handler {
	h := NewOnlineConfHandler(svc)
	withUser := func(fn func(http.ResponseWriter, *http.Request, int64)) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fn(w, r, 5) })
	}
	r := mux.NewRouter()
	r.Handle("/admin/me", withUser(h.Me)).Methods(http.MethodGet)
	r.Handle("/admin/configs/{config_id}", withUser(h.UpdateConfig)).Methods(http.MethodPut)
	r.Handle("/admin/history/{history_id}/revert", withUser(h.RevertHistory)).Methods(http.MethodPost)
	return r
}

func jsonRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestOnlineConfMeIsNotCached(t *testing.T) {
	for _, isAdmin := range []bool{true, false} {
		rec, _ := serve(t, onlineConfRouter(&fakeOnlineConf{isAdmin: isAdmin}), httptest.NewRequest(http.MethodGet, "/admin/me", nil))
		want := http.StatusOK
		if !isAdmin {
			want = http.StatusForbidden
		}
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("admin=%v: got %d, Cache-Control %q", isAdmin, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestOnlineConfUpdateRequiresFullBody(t *testing.T) {
	svc := &fakeOnlineConf{}
	rec, resp := serve(t, onlineConfRouter(svc), jsonRequest(http.MethodPut, "/admin/configs/13", `{"value":10,"version":1}`))

	fields, _ := resp["error"].(map[string]any)["fields"].(map[string]any)
	if rec.Code != http.StatusBadRequest || fields["client_visible"] == nil || fields["description"] == nil {
		t.Fatalf("got %d %v", rec.Code, resp)
	}
	if svc.calls != 0 {
		t.Fatal("incomplete PUT must not reach onlineconf")
	}

	rec, _ = serve(t, onlineConfRouter(svc), jsonRequest(http.MethodPut, "/admin/configs/13",
		`{"value":10,"client_visible":false,"description":"","version":1}`))
	if rec.Code != http.StatusOK || svc.calls != 1 {
		t.Fatalf("full PUT with false and empty string: got %d", rec.Code)
	}
}

func TestOnlineConfRevertRequiresVersion(t *testing.T) {
	svc := &fakeOnlineConf{}
	for _, body := range []string{`{}`, `{"version":0}`} {
		rec, _ := serve(t, onlineConfRouter(svc), jsonRequest(http.MethodPost, "/admin/history/901/revert", body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d", body, rec.Code)
		}
	}
	if svc.calls != 0 {
		t.Fatal("revert without version must not reach onlineconf")
	}
}

func onlineConfStatusError(t *testing.T, code codes.Code, reason string) error {
	t.Helper()
	st, err := status.New(code, "message").WithDetails(&errdetails.ErrorInfo{Domain: "onlineconf", Reason: reason})
	if err != nil {
		t.Fatal(err)
	}
	return st.Err()
}

func TestOnlineConfErrorMapping(t *testing.T) {
	cases := []struct {
		err  error
		want int
		code string
	}{
		{onlineConfStatusError(t, codes.Aborted, "VERSION_CONFLICT"), http.StatusConflict, "VERSION_CONFLICT"},
		{onlineConfStatusError(t, codes.PermissionDenied, "FORBIDDEN"), http.StatusForbidden, "FORBIDDEN"},
		{onlineConfStatusError(t, codes.NotFound, "NOT_FOUND"), http.StatusNotFound, "NOT_FOUND"},
		{onlineConfStatusError(t, codes.InvalidArgument, "VALIDATION_ERROR"), http.StatusBadRequest, "VALIDATION_ERROR"},
		{status.Error(codes.Unavailable, "down"), http.StatusServiceUnavailable, "ONLINECONF_UNAVAILABLE"},
		{onlineConfStatusError(t, codes.Internal, "SOMETHING_NEW"), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR"},
	}
	for _, tc := range cases {
		rec, resp := serve(t, onlineConfRouter(&fakeOnlineConf{err: tc.err}), jsonRequest(http.MethodPost, "/admin/history/901/revert", `{"version":1}`))
		if rec.Code != tc.want || resp["error"].(map[string]any)["code"] != tc.code {
			t.Errorf("%v: got %d %v, want %d %s", tc.err, rec.Code, resp, tc.want, tc.code)
		}
	}
}
