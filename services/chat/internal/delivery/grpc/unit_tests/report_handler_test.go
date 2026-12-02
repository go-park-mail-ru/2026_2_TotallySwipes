package grpc_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	delivery "dating-app/services/chat/internal/delivery/grpc"
	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCreateReport(t *testing.T) {

	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "success", code: codes.OK},
		{name: "invalid author", err: model.ErrInvalidUserID, code: codes.InvalidArgument},
		{name: "invalid target", err: model.ErrInvalidReportTarget, code: codes.InvalidArgument},
		{name: "invalid text", err: model.ErrInvalidReportText, code: codes.InvalidArgument},
		{name: "missing user", err: model.ErrReportTargetNotFound, code: codes.NotFound},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
		{name: "deadline", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{name: "internal", err: errors.New("database password secret"), code: codes.Internal},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := NewMockChatService(gomock.NewController(t))
			serviceErr := tc.err

			if serviceErr != nil {
				serviceErr = fmt.Errorf("repository: %w", serviceErr)
			}

			svc.EXPECT().CreateReport(gomock.Any(), int64(1), model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: "Жалоба"}).Return(serviceErr)
			response, err := delivery.NewChatHandler(svc).CreateReport(context.Background(), &chatpb.CreateReportRequest{Reason: "other",
				UserId: 1, TargetUserId: 2, Text: "Жалоба",
			})

			if status.Code(err) != tc.code || (response != nil) != (tc.code == codes.OK) {
				t.Fatalf("response=%v error=%v, want %v", response, err, tc.code)
			}

			if tc.code == codes.Internal && status.Convert(err).Message() != "internal report error" {
				t.Fatalf("internal error leaked: %v", err)
			}
		})
	}
}

func TestCreateReportMissingRequest(t *testing.T) {

	svc := NewMockChatService(gomock.NewController(t))
	response, err := delivery.NewChatHandler(svc).CreateReport(context.Background(), nil)

	if response != nil || status.Code(err) != codes.InvalidArgument {
		t.Fatalf("response=%v error=%v", response, err)
	}
}
