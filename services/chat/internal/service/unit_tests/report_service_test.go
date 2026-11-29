package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
)

func TestCreateReport(t *testing.T) {

	for _, tc := range []struct {
		name     string
		userID   int64
		input    model.ReportInput
		repoErr  error
		wantErr  error
		callRepo bool
	}{
		{name: "success", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: "Жалоба"}, callRepo: true},
		{name: "spam reason", userID: 1, input: model.ReportInput{Reason: model.ReportReasonSpam, TargetUserID: 2, Text: "Жалоба"}, callRepo: true},
		{name: "missing reason", userID: 1, input: model.ReportInput{TargetUserID: 2, Text: "Жалоба"}, wantErr: model.ErrInvalidReportReason},
		{name: "invalid reason", userID: 1, input: model.ReportInput{Reason: "unknown", TargetUserID: 2, Text: "Жалоба"}, wantErr: model.ErrInvalidReportReason},
		{name: "max length", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: strings.Repeat("я", model.MaxReportTextLength)}, callRepo: true},
		{name: "invalid author", userID: 0, wantErr: model.ErrInvalidUserID},
		{name: "invalid target", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 0, Text: "Жалоба"}, wantErr: model.ErrInvalidReportTarget},
		{name: "self report", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 1, Text: "Жалоба"}, wantErr: model.ErrInvalidReportTarget},
		{name: "empty", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2}, wantErr: model.ErrInvalidReportText},
		{name: "whitespace", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: " \t\n"}, wantErr: model.ErrInvalidReportText},
		{name: "invalid utf8", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: string([]byte{0xff})}, wantErr: model.ErrInvalidReportText},
		{name: "too long", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: strings.Repeat("я", model.MaxReportTextLength+1)}, wantErr: model.ErrInvalidReportText},
		{name: "missing target", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: "Жалоба"}, repoErr: model.ErrReportTargetNotFound, wantErr: model.ErrReportTargetNotFound, callRepo: true},
		{name: "repository error", userID: 1, input: model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: "Жалоба"}, repoErr: dependencyErr, wantErr: dependencyErr, callRepo: true},
	} {
		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)

			if tc.callRepo {
				f.repo.EXPECT().CreateReport(gomock.Any(), tc.userID, tc.input).Return(tc.repoErr)
			}

			if err := f.svc.CreateReport(context.Background(), tc.userID, tc.input); !errors.Is(err, tc.wantErr) {
				t.Fatalf("error=%v, want %v", err, tc.wantErr)
			}
		})
	}
}
