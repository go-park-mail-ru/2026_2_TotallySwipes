package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/config"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/middleware"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc"
)

type userEventStream struct {
	grpc.ClientStream
	ctx    context.Context
	events chan *chatpb.ChatEvent
}

func (s *userEventStream) Recv() (*chatpb.ChatEvent, error) {

	select {
	case event := <-s.events:
		return event, nil
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

type userEventsClient struct {
	chatpb.ChatServiceClient
	events chan *chatpb.ChatEvent
}

func (c *userEventsClient) SubscribeEvents(ctx context.Context, request *chatpb.SubscribeEventsRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[chatpb.ChatEvent], error) {

	return &userEventStream{ctx: ctx, events: c.events}, nil
}

func TestWebSocketDeliversBalanceAndMatchEvents(t *testing.T) {

	issuer := auth.NewJWTIssuer("test-secret", time.Hour)
	token, _, err := issuer.Issue(42, "session")

	if err != nil {
		t.Fatal(err)
	}

	balanceID := "ba62c167-2df6-4608-bf44-e179b499af91"
	matchID := "46d8e56a-b78d-446d-939c-35e965e575be"
	mutualID := "46d8e56a-b78d-446d-939c-35e965e575bf"
	events := make(chan *chatpb.ChatEvent, 4)
	events <- &chatpb.ChatEvent{EventId: balanceID, Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{
		SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
	}}
	events <- &chatpb.ChatEvent{EventId: matchID, Payload: &chatpb.ChatEvent_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"}}}
	events <- &chatpb.ChatEvent{EventId: balanceID, Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{
		SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 0, Version: 15},
	}}
	events <- &chatpb.ChatEvent{EventId: mutualID, Payload: &chatpb.ChatEvent_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: 124, CreationReason: "mutial_like"}}}
	checker := &wsAccessChecker{}
	ws := handler.NewWSHandler(config.WebSocketConfig{
		AllowedOrigins: []string{"https://example.test"}, HandshakeTimeout: time.Second,
		WriteTimeout: time.Second, PongTimeout: 10 * time.Second, PingInterval: time.Second,
		MaxMessageBytes: 2048, SendQueueSize: 4, CommandsQueueSize: 4,
	}, client.NewChatAdapter(&userEventsClient{events: events}), checker)
	server := httptest.NewServer(middleware.Auth(issuer, checker)(ws))
	t.Cleanup(server.Close)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		if err := ws.Shutdown(ctx); err != nil {
			t.Errorf("shutdown websocket: %v", err)
		}
	})
	conn, response, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{
		"Origin": {"https://example.test"}, "Cookie": {"access_token=" + token},
	})

	if response != nil {
		_ = response.Body.Close()
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		`{"type":"superlikes.balance.updated","event_id":"` + balanceID + `","data":{"balance":7,"version":14}}`,
		`{"type":"match.created","event_id":"` + matchID + `","data":{"match_id":123,"creation_reason":"super_like"}}`,
		`{"type":"superlikes.balance.updated","event_id":"` + balanceID + `","data":{"balance":0,"version":15}}`,
		`{"type":"match.created","event_id":"` + mutualID + `","data":{"match_id":124,"creation_reason":"mutial_like"}}`,
	} {
		kind, payload, err := conn.ReadMessage()

		if err != nil || kind != websocket.TextMessage {
			t.Fatalf("read websocket: kind=%d, error=%v", kind, err)
		}

		var got, want any

		if err := json.Unmarshal(payload, &got); err != nil {
			t.Fatal(err)
		}

		if err := json.Unmarshal([]byte(expected), &want); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %s, want %s", payload, expected)
		}
	}
}
