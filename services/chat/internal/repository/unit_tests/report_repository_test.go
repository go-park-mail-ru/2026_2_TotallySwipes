package repository_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/chat/internal/model"
	"github.com/DATA-DOG/go-sqlmock"
)

const createReportQuery = `
    INSERT INTO public.report (author_id, reported_user_id, body, reason)
    SELECT $1, target.id, $3, $4
    FROM public."user" AS target
    WHERE target.id = $2
    RETURNING id`

func TestCreateReport(t *testing.T) {

	dbErr := errors.New("database unavailable")

	for _, tc := range []struct {
		name    string
		rows    *sqlmock.Rows
		dbErr   error
		wantErr error
	}{
		{name: "success", rows: sqlmock.NewRows([]string{"id"}).AddRow(12)},
		{name: "missing user", rows: sqlmock.NewRows([]string{"id"}), wantErr: model.ErrReportTargetNotFound},
		{name: "database error", dbErr: dbErr, wantErr: dbErr},
		{name: "deadline", dbErr: context.DeadlineExceeded, wantErr: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			query := mock.ExpectQuery(createReportQuery).WithArgs(int64(1), int64(2), "Жалоба", "other")

			if tc.dbErr != nil {
				query.WillReturnError(tc.dbErr)
			} else {
				query.WillReturnRows(tc.rows)
			}

			err := repo.CreateReport(context.Background(), 1, model.ReportInput{Reason: model.ReportReasonOther, TargetUserID: 2, Text: "Жалоба"})

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error=%v, want %v", err, tc.wantErr)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
