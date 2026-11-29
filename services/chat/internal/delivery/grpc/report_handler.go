package grpc

import (
	"context"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/chat/internal/model"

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

func (h *ChatHandler) ReviewReport(ctx context.Context, request *chatpb.ReviewReportRequest) (*chatpb.ReviewReportResponse, error) {

	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "missing request")
	}

	report, err := h.chat.ReviewReport(ctx, request.GetUserId(), request.GetReportId(), model.ReportReviewInput{
		Status: model.ReportStatus(request.GetStatus()), BlockUser: request.GetBlockUser(), Comment: request.Comment,
	})

	if err != nil {
		return nil, reportError(ctx, err)
	}

	if report == nil {
		return nil, status.Error(codes.Internal, "internal report error")
	}

	result, err := reportToProto(report)

	if err != nil {
		return nil, reportError(ctx, err)
	}

	return &chatpb.ReviewReportResponse{Report: result}, nil
}

func (h *ChatHandler) GetReports(ctx context.Context, request *chatpb.GetReportsRequest) (*chatpb.GetReportsResponse, error) {

	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "missing request")
	}

	page, err := h.chat.GetReports(ctx, request.GetUserId(), reportsQueryFromProto(request))

	if err != nil {
		return nil, reportError(ctx, err)
	}

	result, err := reportPageToProto(page)

	if err != nil {
		return nil, reportError(ctx, err)
	}

	return &chatpb.GetReportsResponse{Page: result}, nil
}
