package repository

import (
	"context"
	"database/sql"
	"dating-app/services/chat/internal/model"
	"errors"
	"fmt"
)

const createReportQuery = `
    INSERT INTO public.report (author_id, reported_user_id, body)
    SELECT $1, target.id, $3
    FROM public."user" AS target
    WHERE target.id = $2
    RETURNING id`

// CreateReport проверяет наличие адресата и сохраняет жалобу одним запросом.
func (r *ChatRepository) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	var reportID int64

	err := r.db.QueryRowContext(ctx, createReportQuery, userID, in.TargetUserID, in.Text).Scan(&reportID)

	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrReportTargetNotFound
	}

	if err != nil {
		return fmt.Errorf("create report: %w", err)
	}

	return nil
}
