package repository

import (
	"context"
	"database/sql"
	"dating-app/services/chat/internal/model"
	"errors"
	"fmt"
)

const createReportQuery = `
    INSERT INTO public.report (author_id, reported_user_id, body, reason)
    SELECT $1, target.id, $3, $4
    FROM public."user" AS target
    WHERE target.id = $2
    RETURNING id`

// CreateReport проверяет наличие адресата и сохраняет жалобу одним запросом.
func (r *ChatRepository) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	var reportID int64

	err := r.db.QueryRowContext(ctx, createReportQuery, userID, in.TargetUserID, in.Text, in.Reason).Scan(&reportID)

	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrReportTargetNotFound
	}

	if err != nil {
		return fmt.Errorf("create report: %w", err)
	}

	return nil
}

const isReportAdminQuery = `
    SELECT EXISTS (
        SELECT 1 FROM onlineconf.admin WHERE user_id = $1
    )`

func (r *ChatRepository) IsAdmin(ctx context.Context, userID int64) (bool, error) {

	var isAdmin bool

	if err := r.db.QueryRowContext(ctx, isReportAdminQuery, userID).Scan(&isAdmin); err != nil {
		return false, fmt.Errorf("check report admin: %w", err)
	}

	return isAdmin, nil
}

const getReportsQuery = `
    SELECT id, author_id, reported_user_id, reason, body, status,
           created_at, reviewed_by, reviewed_at, review_comment
    FROM public.report
    WHERE status = 'pending'
        AND ($1::BIGINT IS NULL OR id < $1)
    ORDER BY id DESC
    LIMIT $2`

func (r *ChatRepository) GetReports(ctx context.Context, query model.ReportsQuery) (*model.ReportPage, error) {

	if query.Limit < 1 || query.Limit > model.ReportsMaxLimit || query.Cursor != nil && *query.Cursor <= 0 {
		return nil, model.ErrInvalidReportsQuery
	}

	rows, err := r.db.QueryContext(ctx, getReportsQuery, query.Cursor, query.Limit+1)

	if err != nil {
		return nil, fmt.Errorf("get reports: %w", err)
	}
	defer rows.Close()

	page := &model.ReportPage{Items: make([]model.Report, 0, query.Limit)}

	for rows.Next() {

		var report model.Report

		if err := rows.Scan(
			&report.ID, &report.AuthorID, &report.ReportedUserID,
			&report.Reason, &report.Text, &report.Status, &report.CreatedAt,
			&report.ReviewedBy, &report.ReviewedAt, &report.ReviewComment,
		); err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}

		page.Items = append(page.Items, report)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reports: %w", err)
	}

	if len(page.Items) > query.Limit {

		page.Items = page.Items[:query.Limit]
		lastID := page.Items[len(page.Items)-1].ID
		page.NextCursor = &lastID
	}

	return page, nil
}
