package photomoderator_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dating-app/services/profile/internal/model"
	"dating-app/services/profile/internal/provider/photomoderator"
	"dating-app/services/profile/internal/service"
)

var _ service.PhotoModerator = (*photomoderator.PhotoModerator)(nil)

const allowedResponse = `{"allowed":true,"nudity_detected":false,"blocked_image_match":false}`

func photo(t *testing.T) []byte {

	t.Helper()
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAnalyzeSendsRawPhoto(t *testing.T) {

	data := photo(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(body, data) {
			t.Errorf("unexpected photo: %v", err)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/analyze" || r.Header.Get("Content-Type") != "application/octet-stream" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
		}
		_, _ = io.WriteString(w, allowedResponse)
	}))
	defer server.Close()

	result, err := photomoderator.NewPhotoModerator(server.Client(), server.URL+"/analyze").Analyze(context.Background(), data)
	if err != nil || result == nil || !result.Allowed {
		t.Fatalf("got %+v, %v", result, err)
	}
}

func TestAnalyzeResponses(t *testing.T) {

	for _, tc := range []struct {
		name    string
		body    string
		want    model.PhotoModerationResult
		invalid bool
	}{
		{name: "allowed", body: allowedResponse, want: model.PhotoModerationResult{Allowed: true}},
		{name: "animal", body: `{"allowed":false,"nudity_detected":false,"blocked_image_match":false,"animal_detected":true,"nudity_checked":false}`, want: model.PhotoModerationResult{AnimalDetected: true}},
		{name: "animal cannot be allowed", body: `{"allowed":true,"nudity_detected":false,"blocked_image_match":false,"animal_detected":true}`, invalid: true},
		{name: "nudity", body: `{"allowed":false,"nudity_detected":true,"blocked_image_match":false}`, want: model.PhotoModerationResult{NudityDetected: true}},
		{name: "reference", body: `{"allowed":false,"nudity_detected":false,"blocked_image_match":true,"phash_distance":0,"detections":[]}`, want: model.PhotoModerationResult{BlockedImageMatch: true}},
		{name: "both", body: `{"allowed":false,"nudity_detected":true,"blocked_image_match":true}`, want: model.PhotoModerationResult{NudityDetected: true, BlockedImageMatch: true}},
		{name: "missing", body: `{}`, invalid: true},
		{name: "null", body: `{"allowed":null,"nudity_detected":false,"blocked_image_match":false}`, invalid: true},
		{name: "wrong type", body: `{"allowed":"true","nudity_detected":false,"blocked_image_match":false}`, invalid: true},
		{name: "inconsistent", body: `{"allowed":true,"nudity_detected":true,"blocked_image_match":false}`, invalid: true},
		{name: "unknown rejection", body: `{"allowed":false,"nudity_detected":false,"blocked_image_match":false}`, invalid: true},
		{name: "malformed", body: `{`, invalid: true},
		{name: "trailing", body: allowedResponse + `{}`, invalid: true},
		{name: "large", body: strings.Repeat(" ", (64<<10)+1), invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) }))
			defer server.Close()
			result, err := photomoderator.NewPhotoModerator(server.Client(), server.URL).Analyze(context.Background(), photo(t))
			if tc.invalid {
				if result != nil || !errors.Is(err, model.ErrInvalidPhotoModerationResponse) {
					t.Fatalf("got %+v, %v", result, err)
				}
			} else if err != nil || result == nil || *result != tc.want {
				t.Fatalf("got %+v, %v; want %+v", result, err, tc.want)
			}
		})
	}
}

func TestAnalyzeHTTPFailures(t *testing.T) {

	for _, tc := range []struct {
		status int
		want   error
	}{
		{400, model.ErrInvalidPhotoModerationInput},
		{413, model.ErrInvalidPhotoModerationInput},
		{415, model.ErrInvalidPhotoModerationInput},
		{408, model.ErrPhotoModerationTimeout},
		{504, model.ErrPhotoModerationTimeout},
		{503, model.ErrPhotoModerationUnavailable},
		{500, model.ErrPhotoModerationUnavailable},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
		_, err := photomoderator.NewPhotoModerator(server.Client(), server.URL).Analyze(context.Background(), photo(t))
		server.Close()
		if !errors.Is(err, tc.want) {
			t.Fatalf("HTTP %d: %v", tc.status, err)
		}
	}
}

func TestQueueCapacityAndCanceledTasks(t *testing.T) {

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		entered <- struct{}{}
		<-release
		_, _ = io.WriteString(w, allowedResponse)
	}))
	defer server.Close()
	defer close(release)
	provider := photomoderator.NewPhotoModerator(server.Client(), server.URL)
	data := photo(t)
	first := make(chan error, 1)
	go func() { _, err := provider.Analyze(context.Background(), data); first <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	results := make(chan error, photomoderator.QueueSize+1)
	for range photomoderator.QueueSize + 1 {
		go func() { _, err := provider.Analyze(ctx, data); results <- err }()
	}
	select {
	case err := <-results:
		if !errors.Is(err, model.ErrPhotoModerationQueueFull) {
			t.Fatalf("expected queue full, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("queue overflow not detected")
	}
	cancel()
	for range photomoderator.QueueSize {
		select {
		case err := <-results:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("canceled caller is blocked")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("concurrent HTTP calls: %d", calls.Load())
	}
	// После отмены ожидающих задач работник должен обслужить следующий запрос.
	release <- struct{}{}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	go func() { _, err := provider.Analyze(context.Background(), data); first <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("queue did not recover")
	}
	release <- struct{}{}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeTimeoutAndInvalidInput(t *testing.T) {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 20 * time.Millisecond
	provider := photomoderator.NewPhotoModerator(client, server.URL)
	_, err := provider.Analyze(context.Background(), photo(t))
	if !errors.Is(err, model.ErrPhotoModerationTimeout) {
		t.Fatalf("timeout lost: %v", err)
	}
	for _, data := range [][]byte{nil, []byte("not an image"), make([]byte, model.PhotoMaxSize+1)} {
		_, err := provider.Analyze(context.Background(), data)
		if !errors.Is(err, model.ErrInvalidPhotoModerationInput) {
			t.Fatalf("invalid input: %v", err)
		}
	}
}
