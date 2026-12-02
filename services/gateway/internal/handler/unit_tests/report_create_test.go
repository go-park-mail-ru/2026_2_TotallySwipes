package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeCreateReportService struct {
	calls  int
	userID int64
	input  model.ReportInput
	err    error
}

func (f *fakeCreateReportService) CreateReport(_ context.Context, userID int64, input model.ReportInput) error {

	f.calls++
	f.userID, f.input = userID, input

	return f.err
}

func TestReportHandlerCreate(t *testing.T) {

	cases := []struct {
		name        string
		body        string
		contentType string
		err         error
		wantStatus  int
		wantCode    string
		wantCalls   int
	}{
		{name: "created", body: `{"reason":"other","target_user_id":42,"text":"Оскорбления"}`, wantStatus: 201, wantCalls: 1},
		{name: "missing reason", body: `{"target_user_id":42,"text":"Жалоба"}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "unknown reason", body: `{"reason":"unknown","target_user_id":42,"text":"Жалоба"}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "self", body: `{"reason":"other","target_user_id":1,"text":"Жалоба"}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "missing target", body: `{"text":"Жалоба"}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "empty text", body: `{"reason":"other","target_user_id":42,"text":" \t\n"}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "unknown field", body: `{"reason":"other","target_user_id":42,"text":"Жалоба","author_id":99}`, wantStatus: 400, wantCode: "VALIDATION_ERROR"},
		{name: "wrong content type", body: `{}`, contentType: "text/plain", wantStatus: 415, wantCode: "UNSUPPORTED_MEDIA_TYPE"},
		{name: "user missing", body: `{"reason":"other","target_user_id":42,"text":"Жалоба"}`, err: status.Error(codes.NotFound, "missing"), wantStatus: 404, wantCode: "USER_NOT_FOUND", wantCalls: 1},
		{name: "invalid", body: `{"reason":"other","target_user_id":42,"text":"Жалоба"}`, err: status.Error(codes.InvalidArgument, "invalid"), wantStatus: 400, wantCode: "VALIDATION_ERROR", wantCalls: 1},
		{name: "internal", body: `{"reason":"other","target_user_id":42,"text":"Жалоба"}`, err: status.Error(codes.Internal, "private database error"), wantStatus: 500, wantCode: "INTERNAL_SERVER_ERROR", wantCalls: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {

			svc := &fakeCreateReportService{err: tc.err}
			h := handler.NewReportHandler(svc)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/report", strings.NewReader(tc.body))
			contentType := tc.contentType

			if contentType == "" {
				contentType = "application/json"
			}

			request.Header.Set("Content-Type", contentType)
			response := httptest.NewRecorder()
			h.Create(response, request, 1)

			if response.Code != tc.wantStatus || svc.calls != tc.wantCalls {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, svc.calls, response.Body.String())
			}

			if tc.wantCode != "" {

				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}

				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}

				if body.Error.Code != tc.wantCode {
					t.Fatalf("error code=%q, want %q", body.Error.Code, tc.wantCode)
				}
			} else if response.Body.Len() != 0 || svc.userID != 1 || svc.input.TargetUserID != 42 || svc.input.Text != "Оскорбления" {
				t.Fatalf("unexpected result: body=%s service=%+v", response.Body.String(), svc)
			}
		})
	}
}

func TestReportTextLength(t *testing.T) {

	for _, size := range []int{model.MaxReportTextLength, model.MaxReportTextLength + 1} {

		svc := &fakeCreateReportService{}
		h := handler.NewReportHandler(svc)
		body, err := json.Marshal(map[string]any{"reason": "other", "target_user_id": 42, "text": strings.Repeat("я", size)})

		if err != nil {
			t.Fatal(err)
		}

		request := httptest.NewRequest(http.MethodPost, "/api/v1/report", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		h.Create(response, request, 1)
		wantStatus := http.StatusCreated

		if size > model.MaxReportTextLength {
			wantStatus = http.StatusBadRequest
		}

		if response.Code != wantStatus {
			t.Fatalf("length=%d status=%d, want %d", size, response.Code, wantStatus)
		}
	}
}

func (f *fakeCreateReportService) GetReports(context.Context, int64, model.ReportsQuery) (*model.ReportPage, error) {
	panic("unexpected GetReports call")
}

func (f *fakeCreateReportService) ReviewReport(context.Context, int64, int64, model.ReportReviewInput) (*model.Report, error) {
	panic("unexpected ReviewReport call")
}
