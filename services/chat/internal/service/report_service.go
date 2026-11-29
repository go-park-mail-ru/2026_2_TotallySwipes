package service

import (
	"context"
	"dating-app/services/chat/internal/model"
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

	return s.repo.CreateReport(ctx, userID, in)
}
