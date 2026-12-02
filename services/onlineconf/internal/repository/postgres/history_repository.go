package postgres

import (
	"context"
	"database/sql"
	"dating-app/services/onlineconf/internal/model"
	"errors"
	"fmt"
)

func scanHistory(row scanner) (*model.HistoryEntry, error) {

	var (
		h             model.HistoryEntry
		configID      sql.NullInt64
		revertedFrom  sql.NullInt64
		before, after []byte
	)

	err := row.Scan(&h.ID, &configID, &h.Key, &h.Action, &before, &after, &h.Actor.UserID, &h.Actor.Email, &h.CreatedAt, &revertedFrom)

	if err != nil {
		return nil, err
	}

	if configID.Valid {
		h.ConfigID = &configID.Int64
	}

	if revertedFrom.Valid {
		h.RevertedFrom = &revertedFrom.Int64
	}

	h.Before, h.After = before, after

	return &h, nil
}

func (r *ConfigRepository) ListHistory(ctx context.Context, configID, beforeID *int64, limit int) ([]model.HistoryEntry, error) {

	rows, err := r.db.QueryContext(ctx, listHistoryQuery, configID, beforeID, limit)

	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}

	defer rows.Close()

	items := make([]model.HistoryEntry, 0)

	for rows.Next() {
		h, err := scanHistory(rows)

		if err != nil {
			return nil, fmt.Errorf("list history: scan: %w", err)
		}

		items = append(items, *h)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list history: read: %w", err)
	}

	return items, nil
}

func (r *ConfigRepository) GetHistory(ctx context.Context, id int64) (*model.HistoryEntry, error) {

	h, err := scanHistory(r.db.QueryRowContext(ctx, getHistoryQuery, id))

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get history id=%d: %w", id, err)
	}

	return h, nil
}

// insertHistory пишет историю; revision растёт только при изменении настроек - их снимок качают потребители
func insertHistory(ctx context.Context, tx *sql.Tx, configID *int64, key, action string, before, after any, actor int64, revertedFrom *int64) error {

	var keyArg any

	if key != "" {
		keyArg = key
	}

	_, err := tx.ExecContext(ctx, insertHistoryQuery, configID, keyArg, action, jsonArg(before), jsonArg(after), actor, revertedFrom)

	if err != nil {
		return fmt.Errorf("insert history: %w", err)
	}

	if configID == nil {
		return nil
	}

	if _, err := tx.ExecContext(ctx, bumpRevisionQuery); err != nil {
		return fmt.Errorf("bump revision: %w", err)
	}

	return nil
}

const historyColumns = `
	h.id, h.config_id, COALESCE(h.config_key, ''), h.action, h.before, h.after,
	h.actor_id, COALESCE(u.email, ''), h.created_at, h.reverted_from`

const selectHistoryQuery = `
	SELECT ` + historyColumns + `
	FROM onlineconf.history h
	LEFT JOIN public."user" u ON u.id = h.actor_id`

const listHistoryQuery = selectHistoryQuery + `
	WHERE ($1::bigint IS NULL OR h.config_id = $1) AND ($2::bigint IS NULL OR h.id < $2)
	ORDER BY h.id DESC
	LIMIT $3`

const getHistoryQuery = selectHistoryQuery + `
	WHERE h.id = $1`

const insertHistoryQuery = `
	INSERT INTO onlineconf.history (config_id, config_key, action, before, after, actor_id, reverted_from)
	VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, $6, $7)`
