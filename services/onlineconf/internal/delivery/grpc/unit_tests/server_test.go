package grpc_test

import (
	"context"
	delivery "dating-app/services/onlineconf/internal/delivery/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
	"net"
	"testing"
	"time"
)

type blockingHealth struct {
	healthpb.UnimplementedHealthServer
	entered chan struct{}
}

func (h *blockingHealth) Check(ctx context.Context, _ *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	close(h.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}
func TestServeGRPCShutdown(t *testing.T) {
	for _, forced := range []bool{false, true} {
		t.Run(map[bool]string{false: "graceful", true: "active request exceeds timeout"}[forced], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			server := grpc.NewServer()
			defer server.Stop()
			listener := bufconn.Listen(1024 * 1024)
			defer listener.Close()
			health := &blockingHealth{entered: make(chan struct{})}
			healthpb.RegisterHealthServer(server, health)
			marked := make(chan struct{})
			done := make(chan error, 1)
			go func() { done <- delivery.ServeGRPC(ctx, server, listener, time.Millisecond, func() { close(marked) }) }()
			var requestDone chan error
			if forced {
				conn, err := grpc.NewClient("passthrough:///onlineconf-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				requestDone = make(chan error, 1)
				go func() {
					callCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
					defer stop()
					_, err := healthpb.NewHealthClient(conn).Check(callCtx, &healthpb.HealthCheckRequest{})
					requestDone <- err
				}()
				select {
				case <-health.entered:
				case <-time.After(3 * time.Second):
					t.Fatal("request did not reach server")
				}
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("server did not stop")
			}
			select {
			case <-marked:
			default:
				t.Fatal("server was not marked unavailable")
			}
			if forced {
				select {
				case err := <-requestDone:
					if err == nil {
						t.Fatal("expected interrupted RPC")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("RPC did not stop")
				}
			}
		})
	}
}
func TestServeGRPCStartupErrors(t *testing.T) {
	t.Run("stopped server", func(t *testing.T) {
		server := grpc.NewServer()
		server.Stop()
		listener := bufconn.Listen(1024)
		defer listener.Close()
		if err := delivery.ServeGRPC(context.Background(), server, listener, time.Second, func() { t.Error("unexpected shutdown callback") }); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("closed listener", func(t *testing.T) {
		server := grpc.NewServer()
		listener := bufconn.Listen(1024)
		listener.Close()
		if err := delivery.ServeGRPC(context.Background(), server, listener, time.Second, func() { t.Error("unexpected shutdown callback") }); err == nil {
			t.Fatal("expected listener error")
		}
	})
}
