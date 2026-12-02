package onlineconf_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"dating-app/pkg/onlineconf"
	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"

	"google.golang.org/grpc"
)

type fakeReader struct {
	resp  *onlineconfpb.GetSnapshotResponse
	err   error
	calls []*onlineconfpb.GetSnapshotRequest
}

func (f *fakeReader) GetSnapshot(_ context.Context, in *onlineconfpb.GetSnapshotRequest, _ ...grpc.CallOption) (*onlineconfpb.GetSnapshotResponse, error) {
	f.calls = append(f.calls, in)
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

func TestClientReadsSettingsOnEachRequest(t *testing.T) {
	r := &fakeReader{resp: snapshot(5, cfgEntry("profile", "max_photos", "number", "0", true))}
	c := onlineconf.New(r)
	key := "profile.max_photos"
	first, err := c.Get(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := first.Int(key); !ok || v != 0 {
		t.Fatalf("zero must be a value: got %d %v", v, ok)
	}

	r.resp = snapshot(6)
	second, err := c.Get(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if v := second.IntOr(key, 6); v != 6 || second.Revision != 6 {
		t.Fatalf("missing key must use default, got value=%d revision=%d", v, second.Revision)
	}
	if len(r.calls) != 2 || !slices.Equal(r.calls[1].GetKeys(), []string{key}) || r.calls[1].GetKnownRevision() != 0 {
		t.Fatalf("expected two reads without a stored revision: %v", r.calls)
	}

	r.err = errors.New("redis unavailable")
	if _, err := c.Get(t.Context(), key); !onlineconf.IsUnavailable(err) {
		t.Fatalf("expected unavailable from reader, got %v", err)
	}
}

func TestClientValuesOnlyVisible(t *testing.T) {
	r := &fakeReader{resp: snapshot(9,
		flagEntry("true", 0, 104),
		cfgEntry("profile", "max_photos", "number", "6", true),
		cfgEntry("matching", "timepad_events_limit", "number", "10", false),
	)}
	c := onlineconf.New(r)

	rev, flags, config, err := c.ClientValues(t.Context(), 104)
	if err != nil || rev != 9 || !flags["matching.timepad_enabled"] || string(config["profile.max_photos"]) != "6" {
		t.Fatalf("unexpected values: %d %v %v %v", rev, flags, config, err)
	}
	if _, leaked := config["matching.timepad_events_limit"]; leaked {
		t.Fatal("server-only config leaked to client")
	}
	if _, flags, _, err := c.ClientValues(t.Context(), 0); err != nil || flags["matching.timepad_enabled"] {
		t.Fatal("guest must get false")
	}
	if len(r.calls) != 2 || !r.calls[1].GetClientVisibleOnly() {
		t.Fatalf("expected two reads filtered by visibility: %v", r.calls)
	}
}
