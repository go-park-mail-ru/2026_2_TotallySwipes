package photomoderator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"dating-app/services/profile/internal/model"
)

const (
	DefaultEndpoint       = "http://photo-moderator:8080/analyze"
	defaultRequestTimeout = 5 * time.Second
	maxResponseBytes      = 64 << 10
	QueueSize             = 30
	contentTypeBinary     = "application/octet-stream"
	contentTypeJSON       = "application/json"
)

type PhotoModerator struct {
	client   *http.Client
	endpoint string
	queue    chan moderationTask
	mu       sync.Mutex
	running  bool
}

type moderationTask struct {
	ctx    context.Context
	data   []byte
	result chan moderationResult
}

type moderationResult struct {
	value *model.PhotoModerationResult
	err   error
}

func NewPhotoModerator(client *http.Client, endpoint string) *PhotoModerator {

	var httpClient http.Client

	if client != nil {
		httpClient = *client
	}

	if httpClient.Timeout <= 0 {
		httpClient.Timeout = defaultRequestTimeout
	}

	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	if endpoint == "" {
		endpoint = DefaultEndpoint
	}

	return &PhotoModerator{client: &httpClient, endpoint: endpoint, queue: make(chan moderationTask, QueueSize)}
}

func (p *PhotoModerator) Analyze(ctx context.Context, data []byte) (*model.PhotoModerationResult, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if len(data) == 0 || len(data) > model.PhotoMaxSize {
		return nil, model.ErrInvalidPhotoModerationInput
	}

	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, model.ErrInvalidPhotoModerationInput
	}

	task := moderationTask{ctx: ctx, data: bytes.Clone(data), result: make(chan moderationResult, 1)}
	p.mu.Lock()

	select {
	case p.queue <- task:
		if !p.running {
			p.running = true
			go p.processQueue()
		}

	default:
		p.mu.Unlock()
		return nil, model.ErrPhotoModerationQueueFull
	}
	p.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, moderationRequestError(ctx, ctx.Err())

	case result := <-task.result:
		return result.value, result.err
	}
}

func (p *PhotoModerator) processQueue() {

	for {
		p.mu.Lock()

		var task moderationTask

		select {
		case task = <-p.queue:
			p.mu.Unlock()

		default:
			p.running = false
			p.mu.Unlock()
			return
		}

		if err := task.ctx.Err(); err != nil {
			task.result <- moderationResult{err: moderationRequestError(task.ctx, err)}
			continue
		}

		value, err := p.analyze(task.ctx, task.data)
		task.result <- moderationResult{value: value, err: err}
	}
}

func (p *PhotoModerator) analyze(ctx context.Context, data []byte) (*model.PhotoModerationResult, error) {

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(data))

	if err != nil {
		return nil, fmt.Errorf("create photo moderation request: %w: %w", model.ErrPhotoModerationUnavailable, err)
	}

	request.Header.Set("Content-Type", contentTypeBinary)
	request.Header.Set("Accept", contentTypeJSON)
	response, err := p.client.Do(request)

	if err != nil {
		return nil, moderationRequestError(ctx, err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:

	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType:
		return nil, fmt.Errorf("photo moderation returned HTTP %d: %w", response.StatusCode, model.ErrInvalidPhotoModerationInput)

	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return nil, fmt.Errorf("photo moderation returned HTTP %d: %w", response.StatusCode, model.ErrPhotoModerationTimeout)

	default:
		return nil, fmt.Errorf("photo moderation returned HTTP %d: %w", response.StatusCode, model.ErrPhotoModerationUnavailable)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))

	if err != nil {
		return nil, moderationRequestError(ctx, err)
	}

	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("photo moderation response too large: %w", model.ErrInvalidPhotoModerationResponse)
	}

	return moderationResultFromJSON(body)
}

func moderationResultFromJSON(data []byte) (*model.PhotoModerationResult, error) {

	var response moderationResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode photo moderation response: %w: %w", model.ErrInvalidPhotoModerationResponse, err)
	}

	if response.Allowed == nil || response.NudityDetected == nil || response.BlockedImageMatch == nil {
		return nil, fmt.Errorf("missing photo moderation fields: %w", model.ErrInvalidPhotoModerationResponse)
	}

	blocked := *response.NudityDetected ||
		*response.BlockedImageMatch ||
		response.AnimalDetected

	if *response.Allowed == blocked {
		return nil, fmt.Errorf("inconsistent photo moderation result: %w", model.ErrInvalidPhotoModerationResponse)
	}

	return &model.PhotoModerationResult{
		Allowed:           *response.Allowed,
		NudityDetected:    *response.NudityDetected,
		BlockedImageMatch: *response.BlockedImageMatch,
		AnimalDetected:    response.AnimalDetected,
	}, nil
}

func moderationRequestError(ctx context.Context, err error) error {

	if errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("call photo moderation: %w", ctx.Err())
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("call photo moderation: %w: %w", model.ErrPhotoModerationTimeout, ctx.Err())
	}

	var netErr net.Error

	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("call photo moderation: %w: %w", model.ErrPhotoModerationTimeout, err)
	}

	return fmt.Errorf("call photo moderation: %w: %w", model.ErrPhotoModerationUnavailable, err)
}
