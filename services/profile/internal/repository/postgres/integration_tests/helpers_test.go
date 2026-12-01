//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
)

// createUser создаёт пользователя с пустой анкетой, как это делает сервис авторизации при регистрации.
func createUser(ctx context.Context, db *sql.DB, email string) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO "user" (email, password_hash) VALUES ($1, 'test-hash') RETURNING id`, email).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO profile (user_id) VALUES ($1)`, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
