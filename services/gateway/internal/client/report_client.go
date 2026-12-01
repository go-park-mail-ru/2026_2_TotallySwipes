package client

import (
	"context"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/model"
	"fmt"
)

type ReportAdapter struct {
	client chatpb.ChatServiceClient
}

func NewReportAdapter(client chatpb.ChatServiceClient) *ReportAdapter {
	return &ReportAdapter{client: client}
}

func (a *ReportAdapter) GetReports(ctx context.Context, userID int64, query model.ReportsQuery) (*model.ReportPage, error) {

	if query.Limit < 1 || query.Limit > model.ReportsMaxLimit {
		return nil, fmt.Errorf("invalid reports limit")
	}

	response, err := a.client.GetReports(ctx, &chatpb.GetReportsRequest{
		UserId: userID,
		Limit:  int32(query.Limit),
		Cursor: query.Cursor,
	})

	if err != nil {
		return nil, err
	}

	if response == nil {
		return nil, fmt.Errorf("proto: missing get reports response")
	}

	return mapper.ReportPageFromProto(response.GetPage())
}

func (a *ChatAdapter) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	_, err := a.client.CreateReport(ctx, &chatpb.CreateReportRequest{
		UserId:       userID,
		TargetUserId: in.TargetUserID,
		Text:         in.Text,
		Reason:       string(in.Reason),
	})

	return err
}

func (a *ReportAdapter) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	return NewChatAdapter(a.client).CreateReport(ctx, userID, in)
}

func (a *ReportAdapter) ReviewReport(ctx context.Context, userID, reportID int64, command model.ReportReviewInput) (*model.Report, error) {

	response, err := a.client.ReviewReport(ctx, &chatpb.ReviewReportRequest{
		UserId: userID, ReportId: reportID, Status: command.Status,
		BlockUser: command.BlockUser, Comment: command.Comment,
	})

	if err != nil {
		return nil, err
	}

	return mapper.ReportFromProto(response.GetReport())
}
