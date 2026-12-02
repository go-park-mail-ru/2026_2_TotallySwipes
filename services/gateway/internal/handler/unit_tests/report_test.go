package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestParseReportsQuery(t *testing.T) {

	for _, tc := range []struct {
		query  string
		limit  int
		cursor int64
		field  string
	}{
		{query: "", limit: 20},
		{query: "limit=100&cursor=123", limit: 100, cursor: 123},
		{query: "limit=0", field: "limit"},
		{query: "limit=101", field: "limit"},
		{query: "limit=abc", field: "limit"},
		{query: "limit=1&limit=2", field: "limit"},
		{query: "cursor=", field: "cursor"},
		{query: "cursor=0", field: "cursor"},
		{query: "cursor=-1", field: "cursor"},
		{query: "cursor=abc", field: "cursor"},
		{query: "cursor=1.5", field: "cursor"},
		{query: "cursor=9223372036854775808", field: "cursor"},
		{query: "cursor=9223372036854775807", limit: 20, cursor: 9223372036854775807},
		{query: "cursor=a&cursor=b", field: "cursor"},
	} {
		t.Run(tc.query, func(t *testing.T) {

			values, err := url.ParseQuery(tc.query)

			if err != nil {
				t.Fatal(err)
			}

			query, fields := dto.ParseReportsQuery(values)

			if tc.field != "" {

				if fields[tc.field] == "" {
					t.Fatalf("expected error for %s, got %v", tc.field, fields)
				}

				return
			}

			if len(fields) > 0 || query.Limit != tc.limit {
				t.Fatalf("query=%+v errors=%v", query, fields)
			}

			if tc.cursor == 0 && query.Cursor != nil || tc.cursor != 0 && (query.Cursor == nil || *query.Cursor != tc.cursor) {
				t.Fatalf("unexpected cursor: %v", query.Cursor)
			}
		})
	}
}

type fakeReportService struct {
	page   *model.ReportPage
	err    error
	userID int64
	query  model.ReportsQuery
	calls  int
}

func (f *fakeReportService) GetReports(_ context.Context, userID int64, query model.ReportsQuery) (*model.ReportPage, error) {

	f.userID, f.query = userID, query
	f.calls++

	return f.page, f.err
}

func TestReportHandlerList(t *testing.T) {

	for _, tc := range []struct {
		name       string
		query      string
		page       *model.ReportPage
		err        error
		wantStatus int
		wantCode   string
		wantCalls  int
	}{
		{name: "empty page", query: "limit=5&cursor=123", page: &model.ReportPage{}, wantStatus: 200, wantCalls: 1},
		{name: "bad query", query: "limit=0", wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "not admin", err: status.Error(codes.PermissionDenied, "not admin"), wantStatus: 403, wantCode: "ADMIN_ACCESS_DENIED", wantCalls: 1},
		{name: "bad cursor", err: status.Error(codes.InvalidArgument, "bad cursor"), wantStatus: 400, wantCode: "VALIDATION_ERROR", wantCalls: 1},
		{name: "missing page", wantStatus: 500, wantCode: "INTERNAL_SERVER_ERROR", wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := &fakeReportService{page: tc.page, err: tc.err}
			response := httptest.NewRecorder()
			handler.NewReportHandler(svc).List(response, httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports?"+tc.query, nil), 42)

			if response.Code != tc.wantStatus || svc.calls != tc.wantCalls {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, svc.calls, response.Body.String())
			}

			if response.Code == http.StatusOK {

				if response.Body.String() != "{\"items\":[],\"next_cursor\":null}" || svc.userID != 42 || svc.query.Limit != 5 || svc.query.Cursor == nil || *svc.query.Cursor != 123 {
					t.Fatalf("unexpected response or arguments: body=%s service=%+v", response.Body.String(), svc)
				}

				return
			}

			var body dto.ErrorResponse

			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if body.Error.Code != tc.wantCode {
				t.Fatalf("error code=%s, want %s", body.Error.Code, tc.wantCode)
			}
		})
	}
}

func (f *fakeReportService) CreateReport(context.Context, int64, model.ReportInput) error {
	panic("unexpected CreateReport call")
}

func TestReportPageNumericCursor(t *testing.T) {

	next := int64(123)
	data, err := json.Marshal(dto.NewReportPage(&model.ReportPage{NextCursor: &next}))

	if err != nil || string(data) != "{\"items\":[],\"next_cursor\":123}" {
		t.Fatalf("body=%s err=%v", data, err)
	}
}

func (f *fakeReportService) ReviewReport(context.Context, int64, int64, model.ReportReviewInput) (*model.Report, error) {
	panic("unexpected ReviewReport call")
}
