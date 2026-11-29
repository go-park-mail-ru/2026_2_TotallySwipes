package service_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/chat/internal/model"
	"go.uber.org/mock/gomock"
)

func TestGetReports(t *testing.T) {

	cursor := int64(123)

	for _, tc := range []struct {
		name       string
		userID     int64
		query      model.ReportsQuery
		isAdmin    bool
		adminErr   error
		repoErr    error
		wantErr    error
		checkAdmin bool
	}{
		{name: "default limit", userID: 1, isAdmin: true, checkAdmin: true},
		{name: "cursor", userID: 1, query: model.ReportsQuery{Limit: 100, Cursor: &cursor}, isAdmin: true, checkAdmin: true},
		{name: "invalid user", userID: 0, wantErr: model.ErrInvalidUserID},
		{name: "negative limit", userID: 1, query: model.ReportsQuery{Limit: -1}, wantErr: model.ErrInvalidReportsQuery},
		{name: "limit exceeded", userID: 1, query: model.ReportsQuery{Limit: 101}, wantErr: model.ErrInvalidReportsQuery},
		{name: "zero cursor", userID: 1, query: model.ReportsQuery{Cursor: ptr(int64(0))}, wantErr: model.ErrInvalidReportsQuery},
		{name: "negative cursor", userID: 1, query: model.ReportsQuery{Cursor: ptr(int64(-1))}, wantErr: model.ErrInvalidReportsQuery},
		{name: "not admin", userID: 1, wantErr: model.ErrReportAdminRequired, checkAdmin: true},
		{name: "admin check failed", userID: 1, adminErr: dependencyErr, wantErr: dependencyErr, checkAdmin: true},
		{name: "repository failed", userID: 1, isAdmin: true, repoErr: dependencyErr, wantErr: dependencyErr, checkAdmin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {

			f := newFixture(t)
			want := &model.ReportPage{Items: []model.Report{}}

			if tc.checkAdmin {

				admin := f.repo.EXPECT().IsAdmin(gomock.Any(), tc.userID).Return(tc.isAdmin, tc.adminErr)

				if tc.isAdmin && tc.adminErr == nil {

					query := tc.query

					if query.Limit == 0 {
						query.Limit = model.ReportsDefaultLimit
					}

					page := want

					if tc.repoErr != nil {
						page = nil
					}

					f.repo.EXPECT().GetReports(gomock.Any(), query).After(admin).Return(page, tc.repoErr)
				}
			}

			page, err := f.svc.GetReports(context.Background(), tc.userID, tc.query)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error=%v, want %v", err, tc.wantErr)
			}

			if tc.wantErr != nil && page != nil || tc.wantErr == nil && page != want {
				t.Fatalf("unexpected page: %+v", page)
			}
		})
	}
}
