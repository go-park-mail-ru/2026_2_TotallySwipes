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

type stubReviewReportClient struct {
	chatpb.ChatServiceClient
	request  *chatpb.ReviewReportRequest
	response *chatpb.ReviewReportResponse
	err      error
}

func (s *stubReviewReportClient) ReviewReport(_ context.Context, request *chatpb.ReviewReportRequest, _ ...grpc.CallOption) (*chatpb.ReviewReportResponse, error) {

	s.request = request

	return s.response, s.err
}

func TestReportAdapterReview(t *testing.T) {

	comment := "Подтверждено"
	adminID := int64(7)
	reviewedAt := timestamppb.New(time.Now().UTC())
	remote := &stubReviewReportClient{response: &chatpb.ReviewReportResponse{Report: &chatpb.Report{Id: 123, AuthorId: 10, ReportedUserId: 42, Reason: "spam", Text: "Реклама", Status: "resolved", CreatedAt: reviewedAt, ReviewedAt: reviewedAt, ReviewedBy: &adminID, ReviewComment: &comment}}}
	adapter := client.NewReportAdapter(remote)
	command := model.ReportReviewInput{Status: "resolved", BlockUser: true, Comment: &comment}
	report, err := adapter.ReviewReport(context.Background(), 7, 123, command)

	if err != nil {
		t.Fatal(err)
	}

	if remote.request.GetUserId() != 7 || remote.request.GetReportId() != 123 || remote.request.GetStatus() != "resolved" || !remote.request.GetBlockUser() || remote.request.GetComment() != comment {
		t.Fatalf("wrong request: %v", remote.request)
	}

	if report.ID != 123 || report.ReviewedBy == nil || *report.ReviewedBy != 7 || report.ReviewComment == nil || *report.ReviewComment != comment || report.ReviewedAt == nil || !report.ReviewedAt.Equal(reviewedAt.AsTime()) {
		t.Fatalf("wrong response: %+v", report)
	}

	remote.err = errors.New("rpc failure")

	if _, err := adapter.ReviewReport(context.Background(), 7, 123, command); !errors.Is(err, remote.err) {
		t.Fatalf("RPC error lost: %v", err)
	}

	remote.err, remote.response = nil, nil

	if _, err := adapter.ReviewReport(context.Background(), 7, 123, command); err == nil {
		t.Fatal("missing response accepted")
	}
}
