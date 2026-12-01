package postgres_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/auth/internal/model"
	"dating-app/services/auth/internal/repository/postgres"
	"github.com/DATA-DOG/go-sqlmock"
)

func TestUserRepoBlockUser(t *testing.T) {

	failure := errors.New("database error")

	for _, tc := range []struct {
		name         string
		empty        bool
		err, wantErr error
	}{
		{name: "blocked"},
		{name: "missing", empty: true, wantErr: model.ErrNotFound},
		{name: "error", err: failure, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {

			db, mock := newSQLMock(t)
			query := mock.ExpectQuery(`UPDATE public."user" SET is_disabled = TRUE, updated_at = CURRENT_TIMESTAMP WHERE id = $1 RETURNING id`).WithArgs(int64(42))
			rows := sqlmock.NewRows([]string{"id"})

			if !tc.empty {
				rows.AddRow(42)
			}

			if tc.err != nil {
				query.WillReturnError(tc.err)
			} else {
				query.WillReturnRows(rows)
			}

			if err := postgres.NewUserRepository(db).BlockUser(context.Background(), 42); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want=%v", err, tc.wantErr)
			}
		})
	}
}

func TestUserRepoAccountStatusAndAdmin(t *testing.T) {

	db, mock := newSQLMock(t)
	repo := postgres.NewUserRepository(db)
	mock.ExpectQuery(`SELECT EXISTS (SELECT 1 FROM onlineconf.admin WHERE user_id = $1)`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	admin, err := repo.IsAdmin(context.Background(), 7)

	if err != nil || !admin {
		t.Fatalf("admin=%v err=%v", admin, err)
	}

	mock.ExpectQuery(`SELECT id, email, password_hash, is_disabled FROM public."user" WHERE id = $1`).WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"id", "email", "password_hash", "is_disabled"}).AddRow(42, "user@example.com", "hash", true))
	user, err := repo.GetUserByID(context.Background(), 42)

	if err != nil || user.ID != 42 || !user.IsDisabled {
		t.Fatalf("user=%+v err=%v", user, err)
	}
}
