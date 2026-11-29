package grpc_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	delivery "dating-app/services/chat/internal/delivery/grpc"
	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestReviewReport(t *testing.T) {

	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "success", code: codes.OK},
		{name: "not admin", err: model.ErrReportAdminRequired, code: codes.PermissionDenied},
		{name: "missing", err: model.ErrReportNotFound, code: codes.NotFound},
		{name: "reviewed", err: model.ErrReportAlreadyReviewed, code: codes.AlreadyExists},
		{name: "auth unavailable", err: model.ErrReportAuthUnavailable, code: codes.Unavailable},
		{name: "invalid", err: model.ErrInvalidReportReview, code: codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := NewMockChatService(gomock.NewController(t))
			comment := "Подтверждено"
			command := model.ReportReviewInput{Status: model.ReportStatusResolved, BlockUser: true, Comment: &comment}
			reviewedAt := time.Now().UTC()
			report := &model.Report{ID: 123, AuthorID: 10, ReportedUserID: 42, Reason: model.ReportReasonSpam, Text: "Реклама", Status: model.ReportStatusResolved, CreatedAt: reviewedAt.Add(-time.Hour), ReviewedBy: ptr(int64(7)), ReviewedAt: &reviewedAt, ReviewComment: &comment}
			serviceErr := tc.err

			if tc.err != nil {
				serviceErr = fmt.Errorf("private details: %w", tc.err)
				report = nil
			}

			svc.EXPECT().ReviewReport(gomock.Any(), int64(7), int64(123), command).Return(report, serviceErr)
			response, err := delivery.NewChatHandler(svc).ReviewReport(context.Background(), &chatpb.ReviewReportRequest{UserId: 7, ReportId: 123, Status: "resolved", BlockUser: true, Comment: &comment})

			if status.Code(err) != tc.code {
				t.Fatalf("response=%v err=%v want=%v", response, err, tc.code)
			}

			if tc.code == codes.OK && (response.GetReport().GetStatus() != "resolved" || response.GetReport().GetReviewedBy() != 7 || !response.GetReport().GetReviewedAt().AsTime().Equal(reviewedAt) || response.GetReport().GetReviewComment() != comment) {
				t.Fatalf("unexpected review response: %v", response)
			}
		})
	}
}

func TestReviewReportMissingRequest(t *testing.T) {

	svc := NewMockChatService(gomock.NewController(t))
	response, err := delivery.NewChatHandler(svc).ReviewReport(context.Background(), nil)

	if response != nil || status.Code(err) != codes.InvalidArgument {
		t.Fatalf("response=%v err=%v", response, err)
	}
}
