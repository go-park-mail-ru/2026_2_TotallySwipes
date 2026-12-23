package client_test

import (
	"context"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/matching/internal/client"
	"dating-app/services/matching/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

func TestEnsureChatPassesReason(t *testing.T) {

	rpc := NewMockChatServiceClient(gomock.NewController(t))
	want := &chatpb.EnsureChatRequest{MatchId: 20, FirstUserId: 1, SecondUserId: 2, Reason: "super_like"}
	rpc.EXPECT().EnsureChat(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, request *chatpb.EnsureChatRequest, _ ...grpc.CallOption) (*chatpb.EnsureChatResponse, error) {

			if !proto.Equal(request, want) {
				t.Errorf("request = %v, want %v", request, want)
			}

			return &chatpb.EnsureChatResponse{ChatId: "10", Created: true}, nil
		})

	id, created, err := client.NewChatAdapter(rpc).EnsureChat(context.Background(), 20, 1, 2, model.MatchCreationReasonSuperLike)

	if err != nil || id != 10 || !created {
		t.Fatalf("id = %d, created = %v, error = %v", id, created, err)
	}
}
