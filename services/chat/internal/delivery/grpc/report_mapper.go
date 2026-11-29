package grpc

import (
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/chat/internal/model"
	"fmt"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func reportFromProto(request *chatpb.CreateReportRequest) model.ReportInput {

	return model.ReportInput{
		TargetUserID: request.GetTargetUserId(),
		Text:         request.GetText(),
		Reason:       model.ReportReason(request.GetReason()),
	}
}

func reportsQueryFromProto(request *chatpb.GetReportsRequest) model.ReportsQuery {

	return model.ReportsQuery{
		Limit:  int(request.GetLimit()),
		Cursor: request.Cursor,
	}
}

func reportPageToProto(page *model.ReportPage) (*chatpb.ReportPage, error) {

	if page == nil {
		return nil, fmt.Errorf("missing report page")
	}

	result := &chatpb.ReportPage{
		Items:      make([]*chatpb.Report, 0, len(page.Items)),
		NextCursor: page.NextCursor,
	}

	for _, report := range page.Items {
		item, err := reportToProto(&report)
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, item)
	}

	return result, nil
}

func reportToProto(report *model.Report) (*chatpb.Report, error) {

	if report == nil {
		return nil, fmt.Errorf("missing report")
	}

	createdAt := timestamppb.New(report.CreatedAt)

	if err := createdAt.CheckValid(); err != nil {
		return nil, fmt.Errorf("invalid report.created_at: %w", err)
	}

	var reviewedAt *timestamppb.Timestamp

	if report.ReviewedAt != nil {

		reviewedAt = timestamppb.New(*report.ReviewedAt)

		if err := reviewedAt.CheckValid(); err != nil {
			return nil, fmt.Errorf("invalid report.reviewed_at: %w", err)
		}
	}

	return &chatpb.Report{
		Id:             report.ID,
		AuthorId:       report.AuthorID,
		ReportedUserId: report.ReportedUserID,
		Reason:         string(report.Reason),
		Text:           report.Text,
		Status:         string(report.Status),
		CreatedAt:      createdAt,
		ReviewedBy:     report.ReviewedBy,
		ReviewedAt:     reviewedAt,
		ReviewComment:  report.ReviewComment,
	}, nil
}
