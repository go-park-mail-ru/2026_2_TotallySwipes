package postgres

import (
	"context"
	"database/sql"
	"dating-app/services/onlineconf/internal/model"
	"errors"
	"fmt"
)

func (r *ConfigRepository) IsAdmin(ctx context.Context, userID int64) (bool, error) {

	var ok bool

	if err := r.db.QueryRowContext(ctx, isAdminQuery, userID).Scan(&ok); err != nil {
		return false, fmt.Errorf("is admin user_id=%d: %w", userID, err)
	}

	return ok, nil
}

func (r *ConfigRepository) UserByID(ctx context.Context, userID int64) (model.UserRef, error) {

	ref := model.UserRef{UserID: userID}
	err := r.db.QueryRowContext(ctx, getUserByIDQuery, userID).Scan(&ref.Email)

	if errors.Is(err, sql.ErrNoRows) {
		return ref, model.ErrUserNotFound
	}

	if err != nil {
		return ref, fmt.Errorf("get user id=%d: %w", userID, err)
	}

	return ref, nil
}

func (r *ConfigRepository) UserByEmail(ctx context.Context, email string) (model.UserRef, error) {

	var ref model.UserRef
	err := r.db.QueryRowContext(ctx, getUserByEmailQuery, email).Scan(&ref.UserID, &ref.Email)

	if errors.Is(err, sql.ErrNoRows) {
		return ref, model.ErrUserNotFound
	}

	if err != nil {
		return ref, fmt.Errorf("get user by email: %w", err)
	}

	return ref, nil
}

func (r *ConfigRepository) ListAdmins(ctx context.Context) ([]model.Admin, error) {

	rows, err := r.db.QueryContext(ctx, listAdminsQuery)

	if err != nil {
		return nil, fmt.Errorf("list admins: %w", err)
	}

	defer rows.Close()

	admins := make([]model.Admin, 0)

	for rows.Next() {
		var (
			a            model.Admin
			grantedBy    sql.NullInt64
			grantedEmail string
		)

		if err := rows.Scan(&a.UserID, &a.Email, &grantedBy, &grantedEmail, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("list admins: scan: %w", err)
		}

		if grantedBy.Valid {
			a.GrantedBy = &model.UserRef{UserID: grantedBy.Int64, Email: grantedEmail}
		}

		admins = append(admins, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list admins: read: %w", err)
	}

	return admins, nil
}

func (r *ConfigRepository) AddAdmin(ctx context.Context, actor, userID int64, email string) error {

	return r.inTx(ctx, func(tx *sql.Tx) error {

		// таблица раньше строки админа, иначе deadlock с RemoveAdmin
		if _, err := tx.ExecContext(ctx, lockAdminsQuery); err != nil {
			return fmt.Errorf("lock admins: %w", err)
		}

		if err := lockAdmin(ctx, tx, actor); err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, insertAdminQuery, userID, actor)

		if err != nil {
			return fmt.Errorf("insert admin user_id=%d: %w", userID, err)
		}

		if n, _ := res.RowsAffected(); n == 0 {
			return model.ErrAlreadyExists
		}

		after := map[string]any{"user_id": userID, "email": email}

		return insertHistory(ctx, tx, nil, "", model.ActionAdminAdd, nil, after, actor, nil)
	})
}

func (r *ConfigRepository) RemoveAdmin(ctx context.Context, actor, userID int64) error {

	return r.inTx(ctx, func(tx *sql.Tx) error {

		// чтобы два запроса не удалили двух последних админов
		if _, err := tx.ExecContext(ctx, lockAdminsQuery); err != nil {
			return fmt.Errorf("lock admins: %w", err)
		}

		if err := lockAdmin(ctx, tx, actor); err != nil {
			return err
		}

		var count int

		if err := tx.QueryRowContext(ctx, countAdminsQuery).Scan(&count); err != nil {
			return fmt.Errorf("count admins: %w", err)
		}

		var email string
		_ = tx.QueryRowContext(ctx, getUserByIDQuery, userID).Scan(&email)

		res, err := tx.ExecContext(ctx, deleteAdminQuery, userID)

		if err != nil {
			return fmt.Errorf("delete admin user_id=%d: %w", userID, err)
		}

		if n, _ := res.RowsAffected(); n == 0 {
			return model.ErrNotFound
		}

		if count <= 1 {
			return model.ErrLastAdmin
		}

		before := map[string]any{"user_id": userID, "email": email}

		return insertHistory(ctx, tx, nil, "", model.ActionAdminRemove, before, nil, actor, nil)
	})
}

// lockAdmin проверяет, что actor всё ещё админ, и держит его строку до конца транзакции
func lockAdmin(ctx context.Context, tx *sql.Tx, actor int64) error {

	var one int
	err := tx.QueryRowContext(ctx, lockAdminQuery, actor).Scan(&one)

	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotAdmin
	}

	if err != nil {
		return fmt.Errorf("lock admin user_id=%d: %w", actor, err)
	}

	return nil
}

const isAdminQuery = `
	SELECT EXISTS (SELECT 1 FROM onlineconf.admin WHERE user_id = $1)`

const getUserByIDQuery = `
	SELECT email FROM public."user" WHERE id = $1`

const lockAdminQuery = `
	SELECT 1 FROM onlineconf.admin WHERE user_id = $1 FOR SHARE`

const getUserByEmailQuery = `
	SELECT id, email FROM public."user" WHERE lower(email) = lower($1)`

const listAdminsQuery = `
	SELECT a.user_id, COALESCE(u.email, ''), a.granted_by, COALESCE(g.email, ''), a.created_at
	FROM onlineconf.admin a
	LEFT JOIN public."user" u ON u.id = a.user_id
	LEFT JOIN public."user" g ON g.id = a.granted_by
	ORDER BY a.created_at, a.user_id`

const insertAdminQuery = `
	INSERT INTO onlineconf.admin (user_id, granted_by) VALUES ($1, $2)
	ON CONFLICT DO NOTHING`

const lockAdminsQuery = `
	LOCK TABLE onlineconf.admin IN SHARE ROW EXCLUSIVE MODE`

const countAdminsQuery = `
	SELECT count(*) FROM onlineconf.admin`

const deleteAdminQuery = `
	DELETE FROM onlineconf.admin WHERE user_id = $1`
