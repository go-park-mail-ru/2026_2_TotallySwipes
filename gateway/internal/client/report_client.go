package client

import (
	"context"
	"dating-app/gateway/internal/model"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
)

func (a *ChatAdapter) CreateReport(ctx context.Context, userID int64, in model.ReportInput) error {

	_, err := a.client.CreateReport(ctx, &chatpb.CreateReportRequest{
		UserId:       userID,
		TargetUserId: in.TargetUserID,
		Text:         in.Text,
	})

	return err
}
