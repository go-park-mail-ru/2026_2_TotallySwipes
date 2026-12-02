package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/config"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/port"
	"github.com/gorilla/websocket"
)

type wsAccessChecker struct {
	blocked atomic.Bool
	err     error
}

func (c *wsAccessChecker) CheckAccess(_ context.Context, userID int64, sessionID string) error {

	if userID != 42 || sessionID != "session" {
		return model.ErrSessionRevoked
	}

	if c.blocked.Load() {
		return c.err
	}

	return nil
}

type waitingChatStream struct{ ctx context.Context }

func (s *waitingChatStream) Recv() (*model.ChatEvent, error) {
	<-s.ctx.Done()
	return nil, s.ctx.Err()
}

func (*waitingChatStream) Close() error { return nil }

type unusedWSChat struct{}

func (unusedWSChat) SubscribeEvents(ctx context.Context, _ int64) (port.ChatEventStream, error) {
	return &waitingChatStream{ctx: ctx}, nil
}

func (unusedWSChat) SendMessage(context.Context, int64, model.ChatSendMessage) (*model.ChatMessage, error) {
	panic("blocked user must not send messages")
}

func (unusedWSChat) EditMessage(context.Context, int64, model.ChatEditMessage) (*model.ChatMessage, error) {
	panic("unexpected EditMessage")
}

func (unusedWSChat) DeleteMessage(context.Context, int64, model.ChatDeleteMessage) (*model.ChatMessage, error) {
	panic("unexpected DeleteMessage")
}

func (unusedWSChat) ReadChat(context.Context, int64, model.ChatRead) (*model.ChatReadUpdated, error) {
	panic("unexpected ReadChat")
}

func TestWebSocketRejectsRevokedAccess(t *testing.T) {

	for _, tc := range []struct {
		name, reason string
		err          error
		command      bool
	}{
		{name: "blocked command", reason: "ACCOUNT_BLOCKED", err: model.ErrAccountBlocked, command: true},
		{name: "revoked command", reason: "SESSION_REVOKED", err: model.ErrSessionRevoked, command: true},
		{name: "blocked idle socket", reason: "ACCOUNT_BLOCKED", err: model.ErrAccountBlocked},
	} {
		t.Run(tc.name, func(t *testing.T) {

			issuer := auth.NewJWTIssuer("secret", time.Hour)
			token, _, err := issuer.Issue(42, "session")

			if err != nil {
				t.Fatal(err)
			}

			checker := &wsAccessChecker{err: tc.err}
			ws := handler.NewWSHandler(config.WebSocketConfig{
				AllowedOrigins: []string{"https://example.test"}, HandshakeTimeout: time.Second,
				WriteTimeout: time.Second, PongTimeout: 10 * time.Second, PingInterval: time.Second,
				MaxMessageBytes: 2048, SendQueueSize: 4, CommandsQueueSize: 4,
			}, unusedWSChat{}, checker)
			server := httptest.NewServer(middleware.Auth(issuer, checker)(ws))
			defer server.Close()
			defer func() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				_ = ws.Shutdown(ctx)
			}()
			headers := http.Header{"Origin": {"https://example.test"}, "Cookie": {"access_token=" + token}}
			conn, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), headers)

			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			checker.blocked.Store(true)

			if tc.command {

				if err := conn.WriteMessage(websocket.TextMessage, []byte(`{}`)); err != nil {
					t.Fatal(err)
				}
			}

			_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
			_, _, err = conn.ReadMessage()
			var closeErr *websocket.CloseError

			if !errors.As(err, &closeErr) || closeErr.Code != websocket.ClosePolicyViolation || closeErr.Text != tc.reason {
				t.Fatalf("wrong close response: %v", err)
			}
		})
	}
}
