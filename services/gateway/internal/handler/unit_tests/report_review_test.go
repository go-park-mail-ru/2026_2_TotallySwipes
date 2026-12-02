package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeReportReviewService struct {
	userID, reportID int64
	command          model.ReportReviewInput
	calls            int
	report           *model.Report
	err              error
}

func (f *fakeReportReviewService) ReviewReport(_ context.Context, userID, reportID int64, command model.ReportReviewInput) (*model.Report, error) {

	f.calls++
	f.userID, f.reportID, f.command = userID, reportID, command

	return f.report, f.err
}

func (*fakeReportReviewService) GetReports(context.Context, int64, model.ReportsQuery) (*model.ReportPage, error) {
	panic("unexpected GetReports call")
}

func (*fakeReportReviewService) CreateReport(context.Context, int64, model.ReportInput) error {
	panic("unexpected CreateReport call")
}

func TestReportReviewHandler(t *testing.T) {

	for _, tc := range []struct {
		name, id, body string
		err            error
		status, calls  int
		code           string
	}{
		{name: "success", id: "123", body: `{"status":"resolved","block_user":true,"comment":"Подтверждено"}`, status: 200, calls: 1},
		{name: "bad id", id: "abc", body: `{}`, status: 400, code: "VALIDATION_ERROR"},
		{name: "bad decision", id: "123", body: `{"status":"pending"}`, status: 400, code: "VALIDATION_ERROR"},
		{name: "reject with block", id: "123", body: `{"status":"rejected","block_user":true}`, status: 400, code: "VALIDATION_ERROR"},
		{name: "missing", id: "123", body: `{"status":"resolved"}`, err: status.Error(codes.NotFound, "missing"), status: 404, calls: 1, code: "REPORT_NOT_FOUND"},
		{name: "already reviewed", id: "123", body: `{"status":"resolved"}`, err: status.Error(codes.AlreadyExists, "reviewed"), status: 409, calls: 1, code: "REPORT_ALREADY_REVIEWED"},
		{name: "not admin", id: "123", body: `{"status":"resolved"}`, err: status.Error(codes.PermissionDenied, "forbidden"), status: 403, calls: 1, code: "ADMIN_ACCESS_DENIED"},
		{name: "auth unavailable", id: "123", body: `{"status":"resolved","block_user":true}`, err: status.Error(codes.Unavailable, "auth"), status: 503, calls: 1, code: "AUTH_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {

			reviewedAt := time.Now().UTC()
			adminID := int64(7)
			svc := &fakeReportReviewService{report: &model.Report{ID: 123, Reason: "spam", Status: "resolved", ReviewedBy: &adminID, ReviewedAt: &reviewedAt}, err: tc.err}
			request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/reports/"+tc.id+"/review", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			request = mux.SetURLVars(request, map[string]string{"id": tc.id})
			response := httptest.NewRecorder()
			handler.NewReportHandler(svc).Review(response, request, 7)

			if response.Code != tc.status || svc.calls != tc.calls {
				t.Fatalf("status=%d calls=%d body=%s", response.Code, svc.calls, response.Body.String())
			}

			if tc.status == http.StatusOK {

				var result dto.Report

				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}

				if result.ID != 123 || result.Status != "resolved" || result.ReviewedBy == nil || *result.ReviewedBy != 7 || svc.userID != 7 || svc.reportID != 123 || !svc.command.BlockUser || svc.command.Comment == nil || *svc.command.Comment != "Подтверждено" {
					t.Fatalf("wrong result or arguments: result=%+v service=%+v", result, svc)
				}

				return
			}

			var result dto.ErrorResponse

			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Error.Code != tc.code {
				t.Fatalf("wrong error: body=%s err=%v", response.Body.String(), err)
			}
		})
	}
}

func TestReportReasonValidation(t *testing.T) {

	for _, reason := range []model.ReportReason{model.ReportReasonSpam, model.ReportReasonScam, model.ReportReasonFakeProfile, model.ReportReasonHarassment, model.ReportReasonThreats, model.ReportReasonInappropriateContent, model.ReportReasonOther} {

		fields := (dto.ReportRequest{TargetUserID: 2, Text: "Жалоба", Reason: reason}).Validate(1)

		if len(fields) != 0 {
			t.Fatalf("reason=%s fields=%v", reason, fields)
		}
	}

	for _, reason := range []model.ReportReason{"", "unknown"} {

		fields := (dto.ReportRequest{TargetUserID: 2, Text: "Жалоба", Reason: reason}).Validate(1)

		if fields["reason"] == "" {
			t.Fatalf("invalid reason accepted: %q", reason)
		}
	}
}
