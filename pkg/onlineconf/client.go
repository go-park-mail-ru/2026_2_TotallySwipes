package onlineconf

import (
	"context"
	"encoding/json"
	"math"
	"time"

	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	MaxSnapshotSize = 32 << 20
	readTimeout     = 3 * time.Second
)

type Reader interface {
	GetSnapshot(ctx context.Context, in *onlineconfpb.GetSnapshotRequest, opts ...grpc.CallOption) (*onlineconfpb.GetSnapshotResponse, error)
}

type Client struct {
	reader Reader
}

func New(reader Reader) *Client {
	return &Client{reader: reader}
}

func (c *Client) Get(ctx context.Context, keys ...string) (*Snapshot, error) {
	return c.read(ctx, &onlineconfpb.GetSnapshotRequest{Keys: keys})
}

func (c *Client) ClientValues(ctx context.Context, userID int64) (int64, map[string]bool, map[string]json.RawMessage, error) {
	snap, err := c.read(ctx, &onlineconfpb.GetSnapshotRequest{ClientVisibleOnly: true})
	if err != nil {
		return 0, nil, nil, err
	}
	flags, config := snap.clientValues(userID)
	return snap.Revision, flags, config, nil
}

func (c *Client) read(ctx context.Context, request *onlineconfpb.GetSnapshotRequest) (*Snapshot, error) {
	reqCtx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	resp, err := c.reader.GetSnapshot(reqCtx, request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		return nil, unavailable("settings unavailable")
	}
	snap, err := SnapshotFromProto(resp)
	if err != nil {
		return nil, unavailable("invalid settings")
	}
	return snap, nil
}

const unavailableReason = "ONLINECONF_UNAVAILABLE"

func unavailable(message string) error {
	st := status.New(codes.Unavailable, message)
	withDetails, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "onlineconf", Reason: unavailableReason})
	if err != nil {
		return st.Err()
	}
	return withDetails.Err()
}

// IsUnavailable отличает сбой OnlineConf от сбоя сервиса, который вызвал OnlineConf.
func IsUnavailable(err error) bool {
	st := status.Convert(err)
	if st.Code() != codes.Unavailable {
		return false
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetDomain() == "onlineconf" && info.GetReason() == unavailableReason {
			return true
		}
	}
	return false
}

func (s *Snapshot) entry(key string) (*Entry, bool) {
	e, ok := s.Entries[key]
	return e, ok
}

// Flag вычисляет флаг для пользователя; ok = false, если ключа нет
func (s *Snapshot) Flag(key string, userID int64) (enabled bool, ok bool) {
	e, found := s.entry(key)
	if !found || e.Kind != "flag" {
		return false, false
	}
	return Evaluate(e.Flag, userID).Enabled, true
}

func (s *Snapshot) FlagOr(key string, userID int64, def bool) bool {
	if v, ok := s.Flag(key, userID); ok {
		return v
	}
	return def
}

// Int возвращает целое значение; ok = false, если ключа нет (0 - обычное значение)
func (s *Snapshot) Int(key string) (int64, bool) {
	e, found := s.entry(key)
	if !found || e.Kind != "config" || e.ValueType != "number" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(e.Value, &f); err != nil || f != math.Trunc(f) || math.Abs(f) > math.MaxInt64/2 {
		return 0, false
	}
	return int64(f), true
}

func (s *Snapshot) IntOr(key string, def int64) int64 {
	if v, ok := s.Int(key); ok {
		return v
	}
	return def
}

func (s *Snapshot) String(key string) (string, bool) {
	e, found := s.entry(key)
	if !found || e.Kind != "config" || e.ValueType != "string" {
		return "", false
	}
	var value string
	if err := json.Unmarshal(e.Value, &value); err != nil {
		return "", false
	}
	return value, true
}

// JSON раскладывает значение в dst; false, если ключа нет
func (s *Snapshot) JSON(key string, dst any) bool {
	e, found := s.entry(key)
	if !found || e.Kind != "config" {
		return false
	}
	return json.Unmarshal(e.Value, dst) == nil
}

func (s *Snapshot) clientValues(userID int64) (map[string]bool, map[string]json.RawMessage) {
	flags := map[string]bool{}
	config := map[string]json.RawMessage{}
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
	return flags, config
}
