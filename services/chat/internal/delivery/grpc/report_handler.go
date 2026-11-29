package grpc

import (
	"context"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *ChatHandler) CreateReport(ctx context.Context, request *chatpb.CreateReportRequest) (*chatpb.CreateReportResponse, error) {

	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "missing request")
	}

	if err := h.chat.CreateReport(ctx, request.GetUserId(), reportFromProto(request)); err != nil {
		return nil, reportError(ctx, err)
	}

	return &chatpb.CreateReportResponse{}, nil
}
