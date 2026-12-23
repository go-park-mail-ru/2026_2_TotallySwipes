package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/DATA-DOG/go-sqlmock"
)

const swipeKey = "10a981cb-b280-421c-b582-fb9fc67f5171"

func operationRows() *sqlmock.Rows {

	return sqlmock.NewRows([]string{"target_user_id", "action", "match_id", "match_created", "match_reason", "balance_after", "balance_version"})
}

func expectFreshSwipe(mock sqlmock.Sqlmock, action model.SwipeAction) {

	mock.ExpectBegin()
	mock.ExpectExec("matching-operation:").WithArgs(int64(1), swipeKey).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("FROM public.swipe_operation").WithArgs(int64(1), swipeKey).WillReturnRows(operationRows())
	mock.ExpectExec("matching-pair:").WithArgs(int64(1), int64(2)).WillReturnResult(sqlmock.NewResult(0, 1))

	if action != model.SwipeDislike {
		mock.ExpectQuery("SELECT id, creation_reason").WithArgs(int64(1), int64(2)).WillReturnRows(sqlmock.NewRows([]string{"id", "creation_reason"}))
	}
}

func TestSuperlikeTransaction(t *testing.T) {

	errFailure := errors.New("database failure")

	for _, failAt := range []string{"", "match", "operation", "ledger", "commit"} {

		t.Run("fail_"+failAt, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			expectFreshSwipe(mock, model.SwipeSuperLike)
			mock.ExpectQuery("UPDATE public.superlike_wallet").WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"balance", "version"}).AddRow(4, 13))
			mock.ExpectExec("INSERT INTO swipe").WithArgs(int64(102), int64(1), "super_like").WillReturnResult(sqlmock.NewResult(0, 1))
			match := mock.ExpectQuery("INSERT INTO match").WithArgs(int64(1), int64(2), "super_like")

			if failAt == "match" {
				match.WillReturnError(errFailure)
			} else {
				match.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(20))
				operation := mock.ExpectQuery("INSERT INTO public.swipe_operation").WithArgs(int64(1), swipeKey, int64(2), "super_like", int64(20), true, "super_like", int64(4), int64(13))

				if failAt == "operation" {
					operation.WillReturnError(errFailure)
				} else {
					operation.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(30))
					ledger := mock.ExpectExec("INSERT INTO public.superlike_operation").WithArgs(int64(1), int64(4), int64(13), int64(30))

					if failAt == "ledger" {
						ledger.WillReturnError(errFailure)
					} else {
						ledger.WillReturnResult(sqlmock.NewResult(0, 1))
					}
				}
			}

			switch failAt {
			case "":
				mock.ExpectCommit()
			case "commit":
				mock.ExpectCommit().WillReturnError(errFailure)
			default:
				mock.ExpectRollback()
			}

			result, err := postgres.NewSwipeRepository(db).SaveSwipeAndMatch(context.Background(),
				&model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: swipeKey}, 101, 102)

			if failAt != "" {

				if !errors.Is(err, errFailure) || result != nil {
					t.Fatalf("expected rollback: %+v, %v", result, err)
				}

			} else if err != nil || result.Match == nil || result.Match.MatchID != 20 || !result.Match.Created || result.Superlikes.Balance != 4 || result.Replayed {
				t.Fatalf("unexpected result: %+v, %v", result, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSwipeOperationReplay(t *testing.T) {

	for _, target := range []int64{2, 3} {

		db, mock, err := sqlmock.New()

		if err != nil {
			t.Fatal(err)
		}

		mock.ExpectBegin()
		mock.ExpectExec("matching-operation:").WithArgs(int64(1), swipeKey).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery("FROM public.swipe_operation").WithArgs(int64(1), swipeKey).
			WillReturnRows(operationRows().AddRow(target, "super_like", 20, true, "super_like", 4, 13))

		if target == 2 {
			mock.ExpectCommit()
		} else {
			mock.ExpectRollback()
		}

		result, err := postgres.NewSwipeRepository(db).SaveSwipeAndMatch(context.Background(),
			&model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: swipeKey}, 101, 102)

		if target == 2 {

			if err != nil || !result.Match.Created || result.Superlikes.Version != 13 || !result.Replayed {
				t.Fatalf("stored result lost: %+v, %v", result, err)
			}

		} else if !errors.Is(err, model.ErrIdempotencyConflict) {
			t.Fatalf("expected conflict: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}

		db.Close()
	}
}

func TestSuperlikeInsufficientBalance(t *testing.T) {

	for _, missing := range []bool{false, true} {

		db, mock, err := sqlmock.New()

		if err != nil {
			t.Fatal(err)
		}

		expectFreshSwipe(mock, model.SwipeSuperLike)
		mock.ExpectQuery("UPDATE public.superlike_wallet").WithArgs(int64(1)).WillReturnError(sql.ErrNoRows)
		balance := mock.ExpectQuery("SELECT balance, version").WithArgs(int64(1))
		version := int64(12)

		if missing {
			balance.WillReturnError(sql.ErrNoRows)
			version = 0
		} else {
			balance.WillReturnRows(sqlmock.NewRows([]string{"balance", "version"}).AddRow(0, version))
		}

		mock.ExpectRollback()
		_, err = postgres.NewSwipeRepository(db).SaveSwipeAndMatch(context.Background(),
			&model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: swipeKey}, 101, 102)
		var insufficient *model.InsufficientSuperlikesError

		if !errors.As(err, &insufficient) || insufficient.Balance.Version != version {
			t.Fatalf("missing balance in error: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}

		db.Close()
	}
}

func TestSuperlikeExistingMatchDoesNotSpend(t *testing.T) {

	db, mock, err := sqlmock.New()

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec("matching-operation:").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("FROM public.swipe_operation").WillReturnRows(operationRows())
	mock.ExpectExec("matching-pair:").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT id, creation_reason").WillReturnRows(sqlmock.NewRows([]string{"id", "creation_reason"}).AddRow(20, "mutial_like"))
	mock.ExpectRollback()
	_, err = postgres.NewSwipeRepository(db).SaveSwipeAndMatch(context.Background(),
		&model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: swipeKey}, 101, 102)

	if !errors.Is(err, model.ErrMatchAlreadyExists) {
		t.Fatalf("expected existing match: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOrdinarySwipeDoesNotSpend(t *testing.T) {

	for _, action := range []model.SwipeAction{model.SwipeLike, model.SwipeDislike} {

		t.Run(string(action), func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			expectFreshSwipe(mock, action)
			mock.ExpectQuery("SELECT balance, version").WithArgs(int64(1)).WillReturnError(sql.ErrNoRows)
			mock.ExpectExec("INSERT INTO swipe").WithArgs(int64(102), int64(1), string(action)).WillReturnResult(sqlmock.NewResult(0, 1))

			if action == model.SwipeLike {
				mock.ExpectQuery("INSERT INTO match").WithArgs(int64(1), int64(2), int64(101), "mutial_like").WillReturnError(sql.ErrNoRows)
				mock.ExpectQuery("SELECT id, creation_reason").WithArgs(int64(1), int64(2)).WillReturnRows(sqlmock.NewRows([]string{"id", "creation_reason"}))
			}

			mock.ExpectQuery("INSERT INTO public.swipe_operation").WithArgs(int64(1), swipeKey, int64(2), string(action), nil, false, nil, int64(0), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(30))
			mock.ExpectCommit()
			result, err := postgres.NewSwipeRepository(db).SaveSwipeAndMatch(context.Background(), &model.Swipe{AuthorID: 1, TargetID: 2, Action: action, IdempotencyKey: swipeKey}, 101, 102)

			if err != nil || result.Match != nil || result.Superlikes.Balance != 0 {
				t.Fatalf("unexpected result: %+v, %v", result, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
