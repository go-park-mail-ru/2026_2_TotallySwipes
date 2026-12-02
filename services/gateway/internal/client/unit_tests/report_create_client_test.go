package client_test

import (
	"context"
	"errors"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/model"
	"google.golang.org/grpc"
)

type stubCreateReportClient struct {
	chatpb.ChatServiceClient
	request *chatpb.CreateReportRequest
	err     error
}

func (s *stubCreateReportClient) CreateReport(_ context.Context, request *chatpb.CreateReportRequest, _ ...grpc.CallOption) (*chatpb.CreateReportResponse, error) {

	s.request = request

	return &chatpb.CreateReportResponse{}, s.err
}

func TestChatAdapterCreateReport(t *testing.T) {

	remote := &stubCreateReportClient{}
	adapter := client.NewChatAdapter(remote)
	input := model.ReportInput{Reason: model.ReportReasonSpam, TargetUserID: 42, Text: "Жалоба"}

	if err := adapter.CreateReport(context.Background(), 1, input); err != nil {
		t.Fatal(err)
	}

	if remote.request.GetUserId() != 1 || remote.request.GetTargetUserId() != 42 || remote.request.GetText() != input.Text || remote.request.GetReason() != string(input.Reason) {
		t.Fatalf("unexpected request: %v", remote.request)
	}

	remote.err = errors.New("rpc failed")

	if err := adapter.CreateReport(context.Background(), 1, input); !errors.Is(err, remote.err) {
		t.Fatalf("expected RPC error, got %v", err)
	}
}
