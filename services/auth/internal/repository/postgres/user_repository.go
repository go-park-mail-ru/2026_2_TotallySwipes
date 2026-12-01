package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"dating-app/services/auth/internal/model"
)

const insertUserQuery = `INSERT INTO "user" (email, password_hash) VALUES ($1, $2) RETURNING id`

const insertEmptyProfileQuery = `INSERT INTO profile (user_id) VALUES ($1)`

const selectUserByEmailQuery = `SELECT id, email, password_hash, is_disabled FROM "user" WHERE email = $1`

const pgUniqueViolation = "23505"

// isUniqueViolation - ошибка PostgreSQL 23505 (нарушение уникальности)
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

// UserRepo хранит учётные записи пользователей (таблица user).
type UserRepo struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

// CreateUser атомарно создаёт пользователя и пустой профиль; занятый email - model.ErrEmailAlreadyExists
func (r *UserRepo) CreateUser(ctx context.Context, user *model.UserInput) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("create user: begin transaction: %w", err)
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRowContext(ctx,
		insertUserQuery,
		user.Email, user.PasswordHash,
	).Scan(&userID)
	if isUniqueViolation(err) {
		return 0, model.ErrEmailAlreadyExists
	}
	if err != nil {
		return 0, fmt.Errorf("create user: insert user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, insertEmptyProfileQuery, userID); err != nil {
		return 0, fmt.Errorf("create user id=%d: insert profile: %w", userID, err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("create user: commit transaction: %w", err)
	}
	return userID, nil
}

// GetUserByEmail находит пользователя по email или возвращает model.ErrNotFound
func (r *UserRepo) GetUserByEmail(ctx context.Context, email string) (*model.User, error) {

	user := model.User{}

	err := r.db.QueryRowContext(ctx,
		selectUserByEmailQuery,
		email).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.IsDisabled)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user email=%s: %w", email, err)
	}

	return &user, nil
}

const blockUserQuery = `UPDATE public."user" SET is_disabled = TRUE, updated_at = CURRENT_TIMESTAMP WHERE id = $1 RETURNING id`

func (r *UserRepo) BlockUser(ctx context.Context, userID int64) error {

	var id int64
	err := r.db.QueryRowContext(ctx, blockUserQuery, userID).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("block user: %w", err)
	}

	return nil
}

const isAccountAdminQuery = `SELECT EXISTS (SELECT 1 FROM onlineconf.admin WHERE user_id = $1)`

func (r *UserRepo) IsAdmin(ctx context.Context, userID int64) (bool, error) {

	var admin bool

	if err := r.db.QueryRowContext(ctx, isAccountAdminQuery, userID).Scan(&admin); err != nil {
		return false, fmt.Errorf("check account admin: %w", err)
	}

	return admin, nil
}

const selectUserByIDQuery = `SELECT id, email, password_hash, is_disabled FROM public."user" WHERE id = $1`

func (r *UserRepo) GetUserByID(ctx context.Context, userID int64) (*model.User, error) {

	var user model.User
	err := r.db.QueryRowContext(ctx, selectUserByIDQuery, userID).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.IsDisabled)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", err)
	}

	return &user, nil
}
