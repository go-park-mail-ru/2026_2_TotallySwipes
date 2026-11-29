package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dating-app/services/chat/internal/model"
	"dating-app/services/chat/internal/service"
)

const lockReportQuery = `
    SELECT id, author_id, reported_user_id, reason, body, status,
           created_at, reviewed_by, reviewed_at, review_comment
    FROM public.report
    WHERE id = $1
    FOR UPDATE`

const reviewReportQuery = `
    UPDATE public.report
    SET status = $2, reviewed_by = $3, reviewed_at = clock_timestamp(), review_comment = $4
    WHERE id = $1 AND status = 'pending'
    RETURNING id, author_id, reported_user_id, reason, body, status,
              created_at, reviewed_by, reviewed_at, review_comment`

type reportReview struct {
	tx     *sql.Tx
	report model.Report
}

func (r *ChatRepository) BeginReportReview(ctx context.Context, reportID int64) (service.ReportReview, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf("begin report review: %w", err)
	}

	report, err := scanReport(tx.QueryRowContext(ctx, lockReportQuery, reportID))

	if err != nil {
		tx.Rollback()

		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrReportNotFound
		}

		return nil, fmt.Errorf("lock report: %w", err)
	}

	if report.Status != model.ReportStatusPending {
		tx.Rollback()
		return nil, model.ErrReportAlreadyReviewed
	}

	return &reportReview{tx: tx, report: *report}, nil
}

func (r *reportReview) Report() model.Report {
	return r.report
}

func (r *reportReview) Rollback() error {
	return r.tx.Rollback()
}

func (r *reportReview) Complete(ctx context.Context, adminID int64, command model.ReportReviewInput) (*model.Report, error) {

	report, err := scanReport(r.tx.QueryRowContext(ctx, reviewReportQuery, r.report.ID, command.Status, adminID, command.Comment))

	if err != nil {

		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrReportAlreadyReviewed
		}

		return nil, fmt.Errorf("review report: %w", err)
	}

	if err := r.tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit report review: %w", err)
	}

	return report, nil
}

func scanReport(row *sql.Row) (*model.Report, error) {

	var report model.Report

	if err := row.Scan(&report.ID, &report.AuthorID, &report.ReportedUserID,
		&report.Reason, &report.Text, &report.Status, &report.CreatedAt,
		&report.ReviewedBy, &report.ReviewedAt, &report.ReviewComment); err != nil {
		return nil, err
	}

	return &report, nil
}
