package repository_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"dating-app/services/chat/internal/model"
	"github.com/DATA-DOG/go-sqlmock"
)

const isReportAdminQuery = `
    SELECT EXISTS (
        SELECT 1 FROM onlineconf.admin WHERE user_id = $1
    )`

const getReportsQuery = `
    SELECT id, author_id, reported_user_id, reason, body, status,
           created_at, reviewed_by, reviewed_at, review_comment
    FROM public.report
    WHERE status = 'pending'
        AND ($1::BIGINT IS NULL OR id < $1)
    ORDER BY id DESC
    LIMIT $2`

var reportColumns = []string{"id", "author_id", "reported_user_id", "reason", "body", "status", "created_at", "reviewed_by", "reviewed_at", "review_comment"}

func TestIsAdmin(t *testing.T) {

	for _, tc := range []struct {
		name  string
		admin bool
		err   error
	}{
		{name: "admin", admin: true},
		{name: "regular user"},
		{name: "database error", err: errFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			query := mock.ExpectQuery(isReportAdminQuery).WithArgs(int64(7))

			if tc.err != nil {
				query.WillReturnError(tc.err)
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tc.admin))
			}

			admin, err := repo.IsAdmin(context.Background(), 7)

			if !errors.Is(err, tc.err) || admin != tc.admin {
				t.Fatalf("admin=%v err=%v", admin, err)
			}
		})
	}
}

func TestGetReportsPagination(t *testing.T) {

	repo, mock := newRepository(t)
	created := time.Date(2026, 11, 29, 12, 0, 0, 123456000, time.UTC)
	rows := sqlmock.NewRows(reportColumns)

	for _, id := range []int64{30, 20, 10} {
		rows.AddRow(id, 1, 2, "spam", "Жалоба", "pending", created, nil, nil, nil)
	}

	mock.ExpectQuery(getReportsQuery).WithArgs(nil, 3).WillReturnRows(rows).RowsWillBeClosed()
	page, err := repo.GetReports(context.Background(), model.ReportsQuery{Limit: 2})

	if err != nil {
		t.Fatal(err)
	}

	if len(page.Items) != 2 || page.Items[0].ID != 30 || page.Items[1].ID != 20 || page.NextCursor == nil || *page.NextCursor != 20 {
		t.Fatalf("unexpected first page: %+v", page)
	}

	report := page.Items[0]

	if report.AuthorID != 1 || report.ReportedUserID != 2 || report.Reason != model.ReportReasonSpam || report.Text != "Жалоба" || report.Status != model.ReportStatusPending || !report.CreatedAt.Equal(created) || report.ReviewedBy != nil || report.ReviewedAt != nil || report.ReviewComment != nil {
		t.Fatalf("unexpected report: %+v", report)
	}

	mock.ExpectQuery(getReportsQuery).WithArgs(int64(20), 3).WillReturnRows(
		sqlmock.NewRows(reportColumns).AddRow(10, 1, 2, "other", "Другая жалоба", "pending", created, nil, nil, nil),
	)
	page, err = repo.GetReports(context.Background(), model.ReportsQuery{Limit: 2, Cursor: page.NextCursor})

	if err != nil || len(page.Items) != 1 || page.Items[0].ID != 10 || page.NextCursor != nil {
		t.Fatalf("unexpected next page: page=%+v err=%v", page, err)
	}
}

func TestGetReportsEmptyAndErrors(t *testing.T) {

	for _, tc := range []struct {
		name     string
		rows     *sqlmock.Rows
		queryErr error
		wantErr  bool
	}{
		{name: "empty", rows: sqlmock.NewRows(reportColumns)},
		{name: "database error", queryErr: errFailure, wantErr: true},
		{name: "scan error", rows: sqlmock.NewRows(reportColumns).AddRow("invalid id", 1, 2, "spam", "Жалоба", "pending", now, nil, nil, nil), wantErr: true},
		{name: "row error", rows: sqlmock.NewRows(reportColumns).AddRow(1, 1, 2, "spam", "Жалоба", "pending", now, nil, nil, nil).RowError(0, errFailure), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {

			repo, mock := newRepository(t)
			query := mock.ExpectQuery(getReportsQuery).WithArgs(nil, 21)

			if tc.queryErr != nil {
				query.WillReturnError(tc.queryErr)
			} else {
				query.WillReturnRows(tc.rows).RowsWillBeClosed()
			}

			page, err := repo.GetReports(context.Background(), model.ReportsQuery{Limit: 20})

			if (err != nil) != tc.wantErr {
				t.Fatalf("page=%+v err=%v", page, err)
			}

			if !tc.wantErr && (page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil) {
				t.Fatalf("unexpected empty page: %+v", page)
			}
		})
	}
}

func TestGetReportsInvalidCursor(t *testing.T) {

	for _, cursor := range []int64{0, -1, -9223372036854775808} {
		t.Run(strconv.FormatInt(cursor, 10), func(t *testing.T) {

			repo, _ := newRepository(t)
			page, err := repo.GetReports(context.Background(), model.ReportsQuery{Limit: 20, Cursor: &cursor})

			if page != nil || !errors.Is(err, model.ErrInvalidReportsQuery) {
				t.Fatalf("page=%+v err=%v", page, err)
			}
		})
	}
}
