package onlineconf

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"sync/atomic"
	"time"

	onlineconfpb "dating-app/gen/go/onlineconf/v1"

	"google.golang.org/grpc"
)

// MaxSnapshotSize - лимит ответа GetSnapshot для клиента: дефолтных 4 МБ gRPC хватает
// примерно на 400 тысяч исключений, при 10 000 на флаг это всего 40 флагов
const MaxSnapshotSize = 32 << 20

type Reader interface {
	GetSnapshot(ctx context.Context, in *onlineconfpb.GetSnapshotRequest, opts ...grpc.CallOption) (*onlineconfpb.GetSnapshotResponse, error)
}

type Options struct {
	Interval      time.Duration // по умолчанию 15 с
	RetryInterval time.Duration // пока нет первого снимка, по умолчанию 2 с
	Timeout       time.Duration // по умолчанию 5 с
	Logger        *slog.Logger
}

// Client держит снимок настроек в памяти и периодически его обновляет
type Client struct {
	reader      Reader
	opts        Options
	snap        atomic.Pointer[Snapshot]
	lastSuccess atomic.Int64 // unix nano
}

// New создаёт клиента; до первого успешного опроса ключей нет
func New(reader Reader, opts Options) *Client {
	if opts.Interval <= 0 {
		opts.Interval = 15 * time.Second
	}
	if opts.RetryInterval <= 0 {
		opts.RetryInterval = 2 * time.Second
	}
	opts.RetryInterval = min(opts.RetryInterval, opts.Interval)
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Client{reader: reader, opts: opts}
}

// Start делает первый опрос и обновляет снимок в фоне до отмены ctx.
// Пока снимка нет (onlineconf ещё стартует), опрашивает чаще
func (c *Client) Start(ctx context.Context) {
	c.Refresh(ctx)
	go func() {
		timer := time.NewTimer(c.nextPoll())
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				c.Refresh(ctx)
				timer.Reset(c.nextPoll())
			}
		}
	}()
}

func (c *Client) nextPoll() time.Duration {
	if c.snap.Load() == nil {
		return c.opts.RetryInterval
	}
	return c.opts.Interval
}

// Refresh запрашивает снимок; при ошибке остаётся последний успешный
func (c *Client) Refresh(ctx context.Context) {
	var known int64
	if s := c.snap.Load(); s != nil {
		known = s.Revision
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()

	resp, err := c.reader.GetSnapshot(reqCtx, &onlineconfpb.GetSnapshotRequest{KnownRevision: known})
	if err != nil {
		if ctx.Err() == nil {
			c.opts.Logger.Warn("onlineconf: refresh failed, keeping last snapshot", "error", err, "revision", known, "last_success", c.LastSuccess())
		}
		return
	}
	if resp.GetNotModified() {
		c.lastSuccess.Store(time.Now().UnixNano())
		return
	}

	snap, err := SnapshotFromProto(resp)
	if err != nil {
		c.opts.Logger.Error("onlineconf: invalid snapshot rejected", "error", err, "revision", resp.GetRevision())
		return
	}
	c.snap.Store(snap)
	c.lastSuccess.Store(time.Now().UnixNano())
	c.opts.Logger.Info("onlineconf: snapshot updated", "revision", snap.Revision, "entries", len(snap.Entries))
}

// SetSnapshot подменяет снимок, для тестов
func (c *Client) SetSnapshot(s *Snapshot) { c.snap.Store(s) }

// Revision - revision текущего снимка, 0 если снимка нет
func (c *Client) Revision() int64 {
	if s := c.snap.Load(); s != nil {
		return s.Revision
	}
	return 0
}

func (c *Client) LastSuccess() time.Time {
	if n := c.lastSuccess.Load(); n > 0 {
		return time.Unix(0, n)
	}
	return time.Time{}
}

func (c *Client) entry(key string) (*Entry, bool) {
	s := c.snap.Load()
	if s == nil {
		return nil, false
	}
	e, ok := s.Entries[key]
	return e, ok
}

// Flag вычисляет флаг для пользователя; ok = false, если ключа нет
func (c *Client) Flag(key string, userID int64) (enabled bool, ok bool) {
	e, found := c.entry(key)
	if !found || e.Kind != "flag" {
		return false, false
	}
	return Evaluate(e.Flag, userID).Enabled, true
}

func (c *Client) FlagOr(key string, userID int64, def bool) bool {
	if v, ok := c.Flag(key, userID); ok {
		return v
	}
	return def
}

// Int возвращает целое значение; ok = false, если ключа нет (0 - обычное значение)
func (c *Client) Int(key string) (int64, bool) {
	e, found := c.entry(key)
	if !found || e.Kind != "config" || e.ValueType != "number" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(e.Value, &f); err != nil || f != math.Trunc(f) || math.Abs(f) > math.MaxInt64/2 {
		return 0, false
	}
	return int64(f), true
}

func (c *Client) IntOr(key string, def int64) int64 {
	if v, ok := c.Int(key); ok {
		return v
	}
	return def
}

func (c *Client) String(key string) (string, bool) {
	e, found := c.entry(key)
	if !found || e.Kind != "config" || e.ValueType != "string" {
		return "", false
	}
	var s string
	if err := json.Unmarshal(e.Value, &s); err != nil {
		return "", false
	}
	return s, true
}

// JSON раскладывает значение в dst; false, если ключа нет
func (c *Client) JSON(key string, dst any) bool {
	e, found := c.entry(key)
	if !found || e.Kind != "config" {
		return false
	}
	return json.Unmarshal(e.Value, dst) == nil
}

// ClientValues - client_visible настройки, флаги вычислены для userID
func (c *Client) ClientValues(userID int64) (revision int64, flags map[string]bool, config map[string]json.RawMessage) {
	flags = map[string]bool{}
	config = map[string]json.RawMessage{}
	s := c.snap.Load()
	if s == nil {
		return 0, flags, config
	}
	for key, e := range s.Entries {
		if !e.ClientVisible {
			continue
		}
		if e.Kind == "flag" {
			flags[key] = Evaluate(e.Flag, userID).Enabled
		} else {
			config[key] = e.Value
		}
	}
	return s.Revision, flags, config
}
