package onlineconf_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	onlineconfpb "dating-app/gen/go/onlineconf/v1"
	"dating-app/pkg/onlineconf"

	"google.golang.org/grpc"
)

type fakeReader struct {
	resp  *onlineconfpb.GetSnapshotResponse
	err   error
	calls []int64
}

func (f *fakeReader) GetSnapshot(_ context.Context, in *onlineconfpb.GetSnapshotRequest, _ ...grpc.CallOption) (*onlineconfpb.GetSnapshotResponse, error) {
	f.calls = append(f.calls, in.GetKnownRevision())
	return f.resp, f.err
}

func snapshot(rev int64, entries ...*onlineconfpb.SnapshotEntry) *onlineconfpb.GetSnapshotResponse {
	return &onlineconfpb.GetSnapshotResponse{Revision: rev, Entries: entries}
}

func cfgEntry(scope, name, typ, value string, visible bool) *onlineconfpb.SnapshotEntry {
	return &onlineconfpb.SnapshotEntry{Scope: scope, Name: name, Kind: "config", ValueType: typ, ValueJson: []byte(value), ClientVisible: visible, Version: 1}
}

func flagEntry(enabled string, percent int32, include ...int64) *onlineconfpb.SnapshotEntry {
	return &onlineconfpb.SnapshotEntry{Scope: "matching", Name: "timepad_enabled", Kind: "flag", ValueType: "bool",
		ValueJson: []byte(enabled), RolloutPercent: percent, RolloutSalt: "k3f9a1", Include: include, ClientVisible: true, Version: 3}
}

func TestClientMissingVsZero(t *testing.T) {
	r := &fakeReader{resp: snapshot(5, cfgEntry("profile", "max_photos", "number", "0", true))}
	c := onlineconf.New(r, onlineconf.Options{})
	c.Refresh(context.Background())

	if v, ok := c.Int("profile.max_photos"); !ok || v != 0 {
		t.Fatalf("zero must be a value: got %d %v", v, ok)
	}
	if got := c.IntOr("profile.max_photos", 6); got != 0 {
		t.Fatalf("IntOr replaced 0 with default: %d", got)
	}
	if _, ok := c.Int("profile.unknown"); ok {
		t.Fatal("missing key must be ok=false")
	}
	if got := c.IntOr("profile.unknown", 6); got != 6 {
		t.Fatalf("default for missing key: %d", got)
	}
}

func TestClientKeepsSnapshotOnErrorAndInvalid(t *testing.T) {
	r := &fakeReader{resp: snapshot(5, flagEntry("true", 100))}
	c := onlineconf.New(r, onlineconf.Options{})
	c.Refresh(context.Background())
	if !c.FlagOr("matching.timepad_enabled", 7, false) {
		t.Fatal("flag should be on")
	}

	r.resp, r.err = nil, errors.New("unavailable")
	c.Refresh(context.Background())
	if c.Revision() != 5 || !c.FlagOr("matching.timepad_enabled", 7, false) {
		t.Fatal("snapshot must survive reader errors")
	}

	// Невалидная запись отклоняет весь снимок.
	r.err = nil
	r.resp = snapshot(6, flagEntry("false", 0), cfgEntry("profile", "max_photos", "number", `"six"`, true))
	c.Refresh(context.Background())
	if c.Revision() != 5 || !c.FlagOr("matching.timepad_enabled", 7, false) {
		t.Fatal("invalid snapshot must not replace the old one")
	}

	r.resp = &onlineconfpb.GetSnapshotResponse{NotModified: true, Revision: 5}
	c.Refresh(context.Background())
	if r.calls[len(r.calls)-1] != 5 {
		t.Fatal("client must send known revision")
	}
}

func TestClientValuesOnlyVisible(t *testing.T) {
	r := &fakeReader{resp: snapshot(9,
		flagEntry("true", 0, 104),
		cfgEntry("profile", "max_photos", "number", "6", true),
		cfgEntry("matching", "timepad_events_limit", "number", "10", false),
	)}
	c := onlineconf.New(r, onlineconf.Options{})
	c.Refresh(context.Background())

	rev, flags, config := c.ClientValues(104)
	if rev != 9 || !flags["matching.timepad_enabled"] || string(config["profile.max_photos"]) != "6" {
		t.Fatalf("unexpected values: %d %v %v", rev, flags, config)
	}
	if _, leaked := config["matching.timepad_events_limit"]; leaked {
		t.Fatal("server-only config leaked to client")
	}
	if _, flags, _ := c.ClientValues(0); flags["matching.timepad_enabled"] {
		t.Fatal("guest must get false")
	}
}

// flakyReader отвечает ошибкой первые fails раз, дальше снимком
type flakyReader struct {
	mu    sync.Mutex
	fails int
	resp  *onlineconfpb.GetSnapshotResponse
}

func (f *flakyReader) GetSnapshot(context.Context, *onlineconfpb.GetSnapshotRequest, ...grpc.CallOption) (*onlineconfpb.GetSnapshotResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails > 0 {
		f.fails--
		return nil, errors.New("connection refused")
	}
	return f.resp, nil
}

func TestClientRetriesFastUntilFirstSnapshot(t *testing.T) {
	r := &flakyReader{fails: 2, resp: snapshot(5, flagEntry("true", 100))}
	c := onlineconf.New(r, onlineconf.Options{Interval: time.Hour, RetryInterval: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Start(ctx)

	deadline := time.Now().Add(2 * time.Second)
	for c.Revision() != 5 {
		if time.Now().After(deadline) {
			t.Fatal("first snapshot must be retried before the regular interval")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
