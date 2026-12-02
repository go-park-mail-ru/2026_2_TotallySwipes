package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
)

func TestReviewReport(t *testing.T) {

	for _, tc := range []struct {
		name                               string
		status                             model.ReportStatus
		block                              bool
		alreadyReviewed                    bool
		readErr, authErr, saveErr, wantErr error
	}{
		{name: "resolved", status: model.ReportStatusResolved},
		{name: "rejected", status: model.ReportStatusRejected},
		{name: "block recipient", status: model.ReportStatusResolved, block: true},
		{name: "missing report", status: model.ReportStatusResolved, readErr: model.ErrReportNotFound, wantErr: model.ErrReportNotFound},
		{name: "read failure", status: model.ReportStatusResolved, readErr: dependencyErr, wantErr: dependencyErr},
		{name: "already reviewed", status: model.ReportStatusResolved, block: true, alreadyReviewed: true, wantErr: model.ErrReportAlreadyReviewed},
		{name: "auth unavailable", status: model.ReportStatusResolved, block: true, authErr: dependencyErr, wantErr: model.ErrReportAuthUnavailable},
		{name: "admin revoked", status: model.ReportStatusResolved, block: true, authErr: model.ErrReportAdminRequired, wantErr: model.ErrReportAdminRequired},
		{name: "save failure after block", status: model.ReportStatusResolved, block: true, saveErr: dependencyErr, wantErr: dependencyErr},
		{name: "concurrent review after block", status: model.ReportStatusResolved, block: true, saveErr: model.ErrReportAlreadyReviewed, wantErr: model.ErrReportAlreadyReviewed},
	} {
		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)
			command := model.ReportReviewInput{Status: tc.status, BlockUser: tc.block, Comment: ptr("Рассмотрено")}
			admin := f.repo.EXPECT().IsAdmin(gomock.Any(), int64(7)).Return(true, nil)
			read := f.repo.EXPECT().GetReport(gomock.Any(), int64(123)).After(admin)
			want := &model.Report{ID: 123, AuthorID: 10, ReportedUserID: 42, Status: tc.status}

			if tc.readErr != nil {
				read.Return(nil, tc.readErr)
			} else {

				report := &model.Report{ID: 123, AuthorID: 10, ReportedUserID: 42, Status: model.ReportStatusPending}

				if tc.alreadyReviewed {
					report.Status = model.ReportStatusRejected
				}

				read.Return(report, nil)
				last := read

				if !tc.alreadyReviewed {

					if tc.block {
						last = f.accounts.EXPECT().BlockUser(gomock.Any(), int64(7), int64(42)).After(read).Return(tc.authErr)
					}

					if tc.authErr == nil {

						result := want

						if tc.saveErr != nil {
							result = nil
						}

						f.repo.EXPECT().ReviewReport(gomock.Any(), int64(7), int64(123), command).After(last).Return(result, tc.saveErr)
					}
				}
			}

			got, err := f.svc.ReviewReport(context.Background(), 7, 123, command)

			if !errors.Is(err, tc.wantErr) || tc.wantErr != nil && got != nil || tc.wantErr == nil && got != want {
				t.Fatalf("report=%+v err=%v, want %v", got, err, tc.wantErr)
			}
		})
	}
}

func TestReviewReportValidationAndAccess(t *testing.T) {

	for _, tc := range []struct {
		name              string
		adminID, reportID int64
		command           model.ReportReviewInput
		checkAdmin        bool
		adminErr, wantErr error
	}{
		{name: "invalid actor", adminID: 0, reportID: 1, wantErr: model.ErrInvalidUserID},
		{name: "invalid report", adminID: 7, reportID: 0, wantErr: model.ErrInvalidReportReview},
		{name: "pending decision", adminID: 7, reportID: 1, command: model.ReportReviewInput{Status: model.ReportStatusPending}, wantErr: model.ErrInvalidReportReview},
		{name: "reject and block", adminID: 7, reportID: 1, command: model.ReportReviewInput{Status: model.ReportStatusRejected, BlockUser: true}, wantErr: model.ErrInvalidReportReview},
		{name: "long comment", adminID: 7, reportID: 1, command: model.ReportReviewInput{Status: model.ReportStatusResolved, Comment: ptr(strings.Repeat("я", 1001))}, wantErr: model.ErrInvalidReportReview},
		{name: "not admin", adminID: 7, reportID: 1, command: model.ReportReviewInput{Status: model.ReportStatusResolved}, checkAdmin: true, wantErr: model.ErrReportAdminRequired},
		{name: "admin database error", adminID: 7, reportID: 1, command: model.ReportReviewInput{Status: model.ReportStatusResolved}, checkAdmin: true, adminErr: dependencyErr, wantErr: dependencyErr},
	} {
		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)

			if tc.checkAdmin {
				f.repo.EXPECT().IsAdmin(gomock.Any(), tc.adminID).Return(false, tc.adminErr)
			}

			got, err := f.svc.ReviewReport(context.Background(), tc.adminID, tc.reportID, tc.command)

			if got != nil || !errors.Is(err, tc.wantErr) {
				t.Fatalf("report=%+v err=%v, want %v", got, err, tc.wantErr)
			}
		})
	}
}
