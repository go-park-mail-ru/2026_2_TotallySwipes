package service_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
)

func TestReviewReport(t *testing.T) {

	for _, tc := range []struct {
		name                                    string
		status                                  model.ReportStatus
		block                                   bool
		beginErr, authErr, completeErr, wantErr error
	}{
		{name: "resolved", status: model.ReportStatusResolved},
		{name: "rejected", status: model.ReportStatusRejected},
		{name: "block recipient", status: model.ReportStatusResolved, block: true},
		{name: "missing report", status: model.ReportStatusResolved, beginErr: model.ErrReportNotFound, wantErr: model.ErrReportNotFound},
		{name: "already reviewed", status: model.ReportStatusRejected, beginErr: model.ErrReportAlreadyReviewed, wantErr: model.ErrReportAlreadyReviewed},
		{name: "auth unavailable", status: model.ReportStatusResolved, block: true, authErr: dependencyErr, wantErr: model.ErrReportAuthUnavailable},
		{name: "admin revoked", status: model.ReportStatusResolved, block: true, authErr: model.ErrReportAdminRequired, wantErr: model.ErrReportAdminRequired},
		{name: "commit error", status: model.ReportStatusResolved, block: true, completeErr: dependencyErr, wantErr: dependencyErr},
	} {
		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)
			command := model.ReportReviewInput{Status: tc.status, BlockUser: tc.block, Comment: ptr("Рассмотрено")}
			admin := f.repo.EXPECT().IsAdmin(gomock.Any(), int64(7)).Return(true, nil)
			begin := f.repo.EXPECT().BeginReportReview(gomock.Any(), int64(123)).After(admin)
			want := &model.Report{ID: 123, AuthorID: 10, ReportedUserID: 42, Status: tc.status}

			if tc.beginErr != nil {
				begin.Return(nil, tc.beginErr)
			} else {

				review := NewMockReportReview(gomock.NewController(t))
				begin.Return(review, nil)
				review.EXPECT().Rollback().Return(sql.ErrTxDone)
				last := begin

				if tc.block {

					get := review.EXPECT().Report().After(begin).Return(model.Report{ID: 123, AuthorID: 10, ReportedUserID: 42})
					last = f.accounts.EXPECT().BlockUser(gomock.Any(), int64(7), int64(42)).After(get).Return(tc.authErr)
				}

				if tc.authErr == nil {

					result := want

					if tc.completeErr != nil {
						result = nil
					}

					review.EXPECT().Complete(gomock.Any(), int64(7), command).After(last).Return(result, tc.completeErr)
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
