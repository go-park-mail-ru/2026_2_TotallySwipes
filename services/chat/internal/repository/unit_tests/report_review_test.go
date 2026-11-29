package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/chat/internal/model"
	"github.com/DATA-DOG/go-sqlmock"
)

const lockReportQuery = `
    SELECT id, author_id, reported_user_id, reason, body, status,
           created_at, reviewed_by, reviewed_at, review_comment
    FROM public.report
    WHERE id = $1
    FOR UPDATE`

const reviewReportQuery = `
    UPDATE public.report
    SET status = $2, reviewed_by = $3, reviewed_at = clock_timestamp(), review_comment = $4
    WHERE id = $1 AND status = 'pending'
    RETURNING id, author_id, reported_user_id, reason, body, status,
              created_at, reviewed_by, reviewed_at, review_comment`

func TestReportReviewTransaction(t *testing.T) {

	for _, tc := range []struct {
		name                                             string
		beginErr, lockErr, updateErr, commitErr, wantErr error
		empty, reviewed                                  bool
	}{
		{name: "success"},
		{name: "begin error", beginErr: failure, wantErr: failure},
		{name: "missing", empty: true, wantErr: model.ErrReportNotFound},
		{name: "lock error", lockErr: failure, wantErr: failure},
		{name: "already resolved", reviewed: true, wantErr: model.ErrReportAlreadyReviewed},
		{name: "update error", updateErr: failure, wantErr: failure},
		{name: "commit error", commitErr: failure, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			begin := mock.ExpectBegin()

			if tc.beginErr != nil {
				begin.WillReturnError(tc.beginErr)
			} else {

				query := mock.ExpectQuery(lockReportQuery).WithArgs(int64(123))
				rows := sqlmock.NewRows(reportColumns)
				state := "pending"

				if tc.reviewed {
					state = "resolved"
				}

				if !tc.empty {
					rows.AddRow(123, 10, 42, "spam", "Реклама", state, now, nil, nil, nil)
				}

				if tc.lockErr != nil {
					query.WillReturnError(tc.lockErr)
				} else {
					query.WillReturnRows(rows)
				}

				if tc.lockErr != nil || tc.empty || tc.reviewed {
					mock.ExpectRollback()
				} else {

					update := mock.ExpectQuery(reviewReportQuery).WithArgs(int64(123), "resolved", int64(7), "Подтверждено")

					if tc.updateErr != nil {
						update.WillReturnError(tc.updateErr)
						mock.ExpectRollback()
					} else {

						update.WillReturnRows(sqlmock.NewRows(reportColumns).AddRow(123, 10, 42, "spam", "Реклама", "resolved", now, 7, now.Add(time.Minute), "Подтверждено"))
						commit := mock.ExpectCommit()

						if tc.commitErr != nil {
							commit.WillReturnError(tc.commitErr)
						}
					}
				}
			}

			review, err := repo.BeginReportReview(context.Background(), 123)

			if err == nil {

				defer review.Rollback()

				if review.Report().ReportedUserID != 42 {
					t.Fatal("wrong report recipient")
				}

				result, completeErr := review.Complete(context.Background(), 7, model.ReportReviewInput{Status: model.ReportStatusResolved, Comment: ptr("Подтверждено")})
				err = completeErr

				if err == nil && (result.Status != model.ReportStatusResolved || result.ReviewedBy == nil || *result.ReviewedBy != 7 || result.ReviewedAt == nil || result.ReviewComment == nil || *result.ReviewComment != "Подтверждено") {
					t.Fatalf("wrong review result: %+v", result)
				}
			}

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v, want %v", err, tc.wantErr)
			}
		})
	}
}
