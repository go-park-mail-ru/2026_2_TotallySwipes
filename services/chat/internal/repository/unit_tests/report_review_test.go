package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/chat/internal/model"
	"github.com/DATA-DOG/go-sqlmock"
)

const getReportQuery = `
    SELECT id, author_id, reported_user_id, reason, body, status,
           created_at, reviewed_by, reviewed_at, review_comment
    FROM public.report
    WHERE id = $1`

const reviewReportQuery = `
    UPDATE public.report
    SET status = $2, reviewed_by = $3, reviewed_at = clock_timestamp(), review_comment = $4
    WHERE id = $1 AND status = 'pending'
    RETURNING id, author_id, reported_user_id, reason, body, status,
              created_at, reviewed_by, reviewed_at, review_comment`

func TestGetReport(t *testing.T) {

	for _, tc := range []struct {
		name              string
		state             model.ReportStatus
		empty             bool
		queryErr, wantErr error
	}{
		{name: "pending", state: model.ReportStatusPending},
		{name: "already resolved", state: model.ReportStatusResolved},
		{name: "missing", empty: true, wantErr: model.ErrReportNotFound},
		{name: "database error", queryErr: errFailure, wantErr: errFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			query := mock.ExpectQuery(getReportQuery).WithArgs(int64(123))

			if tc.queryErr != nil {
				query.WillReturnError(tc.queryErr)
			} else {

				rows := sqlmock.NewRows(reportColumns)

				if !tc.empty {
					rows.AddRow(123, 10, 42, "spam", "Реклама", tc.state, now, nil, nil, nil)
				}

				query.WillReturnRows(rows)
			}

			report, err := repo.GetReport(context.Background(), 123)

			if !errors.Is(err, tc.wantErr) || tc.wantErr != nil && report != nil {
				t.Fatalf("report=%+v err=%v, want %v", report, err, tc.wantErr)
			}

			if err == nil && (report.ID != 123 || report.ReportedUserID != 42 || report.Status != tc.state) {
				t.Fatalf("wrong report: %+v", report)
			}
		})
	}
}

func TestReviewReport(t *testing.T) {

	for _, tc := range []struct {
		name              string
		state             model.ReportStatus
		empty             bool
		queryErr, wantErr error
	}{
		{name: "resolved", state: model.ReportStatusResolved},
		{name: "rejected", state: model.ReportStatusRejected},
		{name: "concurrent review", state: model.ReportStatusResolved, empty: true, wantErr: model.ErrReportAlreadyReviewed},
		{name: "database error", state: model.ReportStatusResolved, queryErr: errFailure, wantErr: errFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			query := mock.ExpectQuery(reviewReportQuery).WithArgs(int64(123), tc.state, int64(7), "Подтверждено")

			if tc.queryErr != nil {
				query.WillReturnError(tc.queryErr)
			} else {

				rows := sqlmock.NewRows(reportColumns)

				if !tc.empty {
					rows.AddRow(123, 10, 42, "spam", "Реклама", tc.state, now, 7, now.Add(time.Minute), "Подтверждено")
				}

				query.WillReturnRows(rows)
			}

			report, err := repo.ReviewReport(context.Background(), 7, 123, model.ReportReviewInput{Status: tc.state, Comment: ptr("Подтверждено")})

			if !errors.Is(err, tc.wantErr) || tc.wantErr != nil && report != nil {
				t.Fatalf("report=%+v err=%v, want %v", report, err, tc.wantErr)
			}

			if err == nil && (report.Status != tc.state || report.ReviewedBy == nil || *report.ReviewedBy != 7 || report.ReviewedAt == nil || report.ReviewComment == nil || *report.ReviewComment != "Подтверждено") {
				t.Fatalf("wrong review result: %+v", report)
			}
		})
	}
}
