package grpc_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	delivery "dating-app/services/chat/internal/delivery/grpc"
	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestGetReportsMapping(t *testing.T) {

	svc := NewMockChatService(gomock.NewController(t))
	cursor, next := int64(200), int64(123)
	created := time.Date(2026, 11, 29, 12, 0, 0, 123456000, time.UTC)
	page := &model.ReportPage{
		Items:      []model.Report{{ID: 123, AuthorID: 10, ReportedUserID: 42, Reason: model.ReportReasonSpam, Text: "Реклама", Status: model.ReportStatusPending, CreatedAt: created}},
		NextCursor: &next,
	}
	svc.EXPECT().GetReports(gomock.Any(), int64(7), model.ReportsQuery{Limit: 20, Cursor: &cursor}).Return(page, nil)
	response, err := delivery.NewChatHandler(svc).GetReports(context.Background(), &chatpb.GetReportsRequest{UserId: 7, Limit: 20, Cursor: &cursor})
	want := &chatpb.GetReportsResponse{Page: &chatpb.ReportPage{
		Items:      []*chatpb.Report{{Id: 123, AuthorId: 10, ReportedUserId: 42, Reason: "spam", Text: "Реклама", Status: "pending", CreatedAt: timestamppb.New(created)}},
		NextCursor: &next,
	}}

	if err != nil || !proto.Equal(response, want) {
		t.Fatalf("response=%v err=%v, want %v", response, err, want)
	}
}

func TestGetReportsEmpty(t *testing.T) {

	svc := NewMockChatService(gomock.NewController(t))
	svc.EXPECT().GetReports(gomock.Any(), int64(7), model.ReportsQuery{}).Return(&model.ReportPage{Items: []model.Report{}}, nil)
	response, err := delivery.NewChatHandler(svc).GetReports(context.Background(), &chatpb.GetReportsRequest{UserId: 7})

	if err != nil || response.GetPage() == nil || len(response.GetPage().GetItems()) != 0 || response.GetPage().NextCursor != nil {
		t.Fatalf("response=%v err=%v", response, err)
	}
}

func TestGetReportsErrors(t *testing.T) {

	for _, tc := range []struct {
		name string
		err  error
		page *model.ReportPage
		code codes.Code
	}{
		{name: "invalid user", err: model.ErrInvalidUserID, code: codes.InvalidArgument},
		{name: "invalid query", err: model.ErrInvalidReportsQuery, code: codes.InvalidArgument},
		{name: "not admin", err: model.ErrReportAdminRequired, code: codes.PermissionDenied},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
		{name: "deadline", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{name: "database error", err: errors.New("database password secret"), code: codes.Internal},
		{name: "nil page", code: codes.Internal},
		{name: "invalid timestamp", page: &model.ReportPage{Items: []model.Report{{CreatedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}}}, code: codes.Internal},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := NewMockChatService(gomock.NewController(t))
			serviceErr := tc.err

			if serviceErr != nil {
				serviceErr = fmt.Errorf("private details: %w", serviceErr)
			}

			svc.EXPECT().GetReports(gomock.Any(), int64(7), model.ReportsQuery{Limit: 20}).Return(tc.page, serviceErr)
			response, err := delivery.NewChatHandler(svc).GetReports(context.Background(), &chatpb.GetReportsRequest{UserId: 7, Limit: 20})

			if response != nil || status.Code(err) != tc.code {
				t.Fatalf("response=%v err=%v, want %v", response, err, tc.code)
			}

			if tc.code == codes.Internal && status.Convert(err).Message() != "internal report error" {
				t.Fatalf("internal details leaked: %v", err)
			}
		})
	}
}

func TestGetReportsMissingRequest(t *testing.T) {

	svc := NewMockChatService(gomock.NewController(t))
	response, err := delivery.NewChatHandler(svc).GetReports(context.Background(), nil)

	if response != nil || status.Code(err) != codes.InvalidArgument {
		t.Fatalf("response=%v err=%v", response, err)
	}
}
