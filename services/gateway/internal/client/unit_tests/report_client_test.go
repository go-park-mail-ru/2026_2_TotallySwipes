package client_test

import (
	"context"
	"errors"
	"testing"
	"time"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/model"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type stubReportClient struct {
	chatpb.ChatServiceClient
	request  *chatpb.GetReportsRequest
	response *chatpb.GetReportsResponse
	err      error
}

func (s *stubReportClient) GetReports(_ context.Context, request *chatpb.GetReportsRequest, _ ...grpc.CallOption) (*chatpb.GetReportsResponse, error) {

	s.request = request

	return s.response, s.err
}

func TestReportAdapterGetReports(t *testing.T) {

	cursor, next := int64(200), int64(123)
	created := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	remote := &stubReportClient{response: &chatpb.GetReportsResponse{Page: &chatpb.ReportPage{
		Items:      []*chatpb.Report{{Id: 123, AuthorId: 10, ReportedUserId: 42, Reason: "spam", Text: "Реклама", Status: "pending", CreatedAt: timestamppb.New(created)}},
		NextCursor: &next,
	}}}
	adapter := client.NewReportAdapter(remote)
	query := model.ReportsQuery{Limit: 20, Cursor: &cursor}
	page, err := adapter.GetReports(context.Background(), 7, query)

	if err != nil {
		t.Fatal(err)
	}

	if remote.request.GetUserId() != 7 || remote.request.GetLimit() != 20 || remote.request.Cursor == nil || remote.request.GetCursor() != cursor {
		t.Fatalf("unexpected request: %v", remote.request)
	}

	if len(page.Items) != 1 || page.NextCursor == nil || *page.NextCursor != next {
		t.Fatalf("unexpected page: %+v", page)
	}

	report := page.Items[0]

	if report.ID != 123 || report.AuthorID != 10 || report.ReportedUserID != 42 || report.Reason != "spam" || report.Text != "Реклама" || report.Status != "pending" || !report.CreatedAt.Equal(created) || report.ReviewedBy != nil || report.ReviewedAt != nil || report.ReviewComment != nil {
		t.Fatalf("unexpected report: %+v", report)
	}

	remote.response = &chatpb.GetReportsResponse{Page: &chatpb.ReportPage{}}
	page, err = adapter.GetReports(context.Background(), 7, model.ReportsQuery{Limit: 20})

	if err != nil || page.Items == nil || page.NextCursor != nil || remote.request.Cursor != nil {
		t.Fatalf("empty page or optional cursor lost: page=%+v err=%v", page, err)
	}

	remote.err = errors.New("rpc error")

	if _, err := adapter.GetReports(context.Background(), 7, query); !errors.Is(err, remote.err) {
		t.Fatalf("expected RPC error, got %v", err)
	}

	remote.err = nil
	remote.response = nil

	if _, err := adapter.GetReports(context.Background(), 7, query); err == nil {
		t.Fatal("missing response accepted")
	}

	remote.response = &chatpb.GetReportsResponse{}

	if _, err := adapter.GetReports(context.Background(), 7, query); err == nil {
		t.Fatal("missing page accepted")
	}

	remote.response.Page = &chatpb.ReportPage{Items: []*chatpb.Report{{Id: 1, AuthorId: 2, ReportedUserId: 3}}}

	if _, err := adapter.GetReports(context.Background(), 7, query); err == nil {
		t.Fatal("missing created_at accepted")
	}
}
