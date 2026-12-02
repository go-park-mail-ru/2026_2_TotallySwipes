package mapper

import (
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/model"
	"fmt"
	"time"
)

func ReportPageFromProto(page *chatpb.ReportPage) (*model.ReportPage, error) {

	if page == nil {
		return nil, fmt.Errorf("proto: missing report page")
	}

	result := &model.ReportPage{
		Items:      make([]model.Report, 0, len(page.GetItems())),
		NextCursor: page.NextCursor,
	}

	for _, report := range page.GetItems() {

		item, err := ReportFromProto(report)

		if err != nil {
			return nil, err
		}

		result.Items = append(result.Items, *item)
	}

	return result, nil
}

func ReportFromProto(report *chatpb.Report) (*model.Report, error) {

	if report == nil {
		return nil, fmt.Errorf("proto: missing report")
	}

	if report.GetId() <= 0 || report.GetAuthorId() <= 0 || report.GetReportedUserId() <= 0 {
		return nil, fmt.Errorf("proto: report identifiers must be positive")
	}

	if err := report.GetCreatedAt().CheckValid(); err != nil {
		return nil, fmt.Errorf("proto: invalid report.created_at: %w", err)
	}

	var reviewedAt *time.Time

	if report.GetReviewedAt() != nil {

		if err := report.GetReviewedAt().CheckValid(); err != nil {
			return nil, fmt.Errorf("proto: invalid report.reviewed_at: %w", err)
		}

		value := report.GetReviewedAt().AsTime()
		reviewedAt = &value
	}

	return &model.Report{
		ID:             report.GetId(),
		AuthorID:       report.GetAuthorId(),
		ReportedUserID: report.GetReportedUserId(),
		Reason:         report.GetReason(),
		Text:           report.GetText(),
		Status:         report.GetStatus(),
		CreatedAt:      report.GetCreatedAt().AsTime(),
		ReviewedBy:     report.ReviewedBy,
		ReviewedAt:     reviewedAt,
		ReviewComment:  report.ReviewComment,
	}, nil
}
