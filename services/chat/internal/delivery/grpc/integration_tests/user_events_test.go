package grpc_test

import (
	"context"
	"net"
	"testing"
	"time"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/chat/internal/broker"
	delivery "dating-app/services/chat/internal/delivery/grpc"
	"dating-app/services/chat/internal/service"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type readyBroker struct {
	*broker.MemoryBroker
	ready chan int64
}

func (b *readyBroker) Subscribe(ctx context.Context, userID int64) (service.ChatEventsStream, error) {

	stream, err := b.MemoryBroker.Subscribe(ctx, userID)

	if err == nil {
		b.ready <- userID
	}

	return stream, err
}

func TestPublishUserEventReachesSubscribers(t *testing.T) {

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	listener := bufconn.Listen(1024 * 1024)
	t.Cleanup(func() { _ = listener.Close() })
	memory := &readyBroker{MemoryBroker: broker.NewMemoryBroker(10), ready: make(chan int64, 3)}
	chat := service.NewChatService(nil, nil, memory, nil, nil, nil, nil)
	server := grpc.NewServer()
	chatpb.RegisterChatServiceServer(server, delivery.NewChatHandler(chat))
	t.Cleanup(server.Stop)
	go func() { _ = server.Serve(listener) }()
	conn, err := grpc.NewClient("passthrough:///chat-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })
	client := chatpb.NewChatServiceClient(conn)
	var streams []grpc.ServerStreamingClient[chatpb.ChatEvent]

	for _, userID := range []int64{42, 42, 43} {
		stream, err := client.SubscribeEvents(ctx, &chatpb.SubscribeEventsRequest{UserId: userID})

		if err != nil {
			t.Fatal(err)
		}

		streams = append(streams, stream)

		select {
		case <-memory.ready:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	balanceID, matchID := uuid.NewString(), uuid.NewString()
	_, err = client.PublishUserEvent(ctx, &chatpb.PublishUserEventRequest{
		UserId: 42, EventId: balanceID,
		Payload: &chatpb.PublishUserEventRequest_SuperlikesBalanceUpdated{
			SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	_, err = client.PublishUserEvent(ctx, &chatpb.PublishUserEventRequest{
		UserId: 43, EventId: matchID,
		Payload: &chatpb.PublishUserEventRequest_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"}},
	})

	if err != nil {
		t.Fatal(err)
	}

	for i, stream := range streams {
		event, err := stream.Recv()

		if err != nil {
			t.Fatal(err)
		}

		if i < 2 {

			if event.GetEventId() != balanceID || event.GetSuperlikesBalanceUpdated() == nil ||
				event.GetSuperlikesBalanceUpdated().GetBalance() != 7 || event.GetSuperlikesBalanceUpdated().GetVersion() != 14 {
				t.Fatalf("incorrect balance delivery: %v", event)
			}

		} else if event.GetEventId() != matchID || event.GetMatchCreated() == nil || event.GetMatchCreated().GetMatchId() != 123 || event.GetMatchCreated().GetCreationReason() != "super_like" {
			t.Fatalf("incorrect match delivery: %v", event)
		}
	}
}
