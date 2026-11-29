package service

import (
	"context"
	"dating-app/services/chat/internal/model"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

func (s *ChatService) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	if userID <= 0 {
		return model.ErrInvalidUserID
	}

	if in.TargetUserID <= 0 || in.TargetUserID == userID {
		return model.ErrInvalidReportTarget
	}

	if !utf8.ValidString(in.Text) || strings.TrimSpace(in.Text) == "" || utf8.RuneCountInString(in.Text) > model.MaxReportTextLength {
		return model.ErrInvalidReportText
	}

	if !in.Reason.Valid() {
		return model.ErrInvalidReportReason
	}

	return s.repo.CreateReport(ctx, userID, in)
}

func (s *ChatService) ReviewReport(ctx context.Context, adminID, reportID int64, command model.ReportReviewInput) (*model.Report, error) {

	if adminID <= 0 {
		return nil, model.ErrInvalidUserID
	}

	if reportID <= 0 || command.Status != model.ReportStatusResolved && command.Status != model.ReportStatusRejected || command.BlockUser && command.Status != model.ReportStatusResolved {
		return nil, model.ErrInvalidReportReview
	}

	if command.Comment != nil && (!utf8.ValidString(*command.Comment) || utf8.RuneCountInString(*command.Comment) > model.MaxReportReviewCommentLength) {
		return nil, model.ErrInvalidReportReview
	}

	isAdmin, err := s.repo.IsAdmin(ctx, adminID)

	if err != nil {
		return nil, err
	}

	if !isAdmin {
		return nil, model.ErrReportAdminRequired
	}

	review, err := s.repo.BeginReportReview(ctx, reportID)

	if err != nil {
		return nil, err
	}
	defer review.Rollback()

	if command.BlockUser {

		if s.accounts == nil {
			return nil, model.ErrReportAuthUnavailable
		}

		if err := s.accounts.BlockUser(ctx, adminID, review.Report().ReportedUserID); err != nil {

			if errors.Is(err, model.ErrReportAdminRequired) {
				return nil, err
			}

			return nil, fmt.Errorf("%w: %w", model.ErrReportAuthUnavailable, err)
		}
	}

	return review.Complete(ctx, adminID, command)
}

func (s *ChatService) GetReports(ctx context.Context, userID int64, query model.ReportsQuery) (*model.ReportPage, error) {

	if userID <= 0 {
		return nil, model.ErrInvalidUserID
	}

	if query.Limit == 0 {
		query.Limit = model.ReportsDefaultLimit
	}

	if query.Limit < 1 || query.Limit > model.ReportsMaxLimit || query.Cursor != nil && *query.Cursor <= 0 {
		return nil, model.ErrInvalidReportsQuery
	}

	isAdmin, err := s.repo.IsAdmin(ctx, userID)

	if err != nil {
		return nil, err
	}

	if !isAdmin {
		return nil, model.ErrReportAdminRequired
	}

	return s.repo.GetReports(ctx, query)
}
