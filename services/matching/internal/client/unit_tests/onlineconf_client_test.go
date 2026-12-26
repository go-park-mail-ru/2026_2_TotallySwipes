package client

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"dating-app/pkg/onlineconf"
	"dating-app/services/matching/internal/client"
)

type stubRuntimeConfig struct {
	flags map[string]bool
	ints  map[string]int64
}

func (s stubRuntimeConfig) Get(context.Context, ...string) (*onlineconf.Snapshot, error) {

	entries := make(map[string]*onlineconf.Entry)
	for key, enabled := range s.flags {
		entries[key] = &onlineconf.Entry{Kind: "flag", Flag: onlineconf.Flag{Enabled: enabled, RolloutPercent: 100}}
	}
	for key, value := range s.ints {
		entries[key] = &onlineconf.Entry{Kind: "config", ValueType: "number", Value: json.RawMessage(strconv.FormatInt(value, 10))}
	}
	return &onlineconf.Snapshot{Entries: entries}, nil
}

func TestOnlineConfAdapterTimepadDisabledWithoutKey(t *testing.T) {

	adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{})
	enabled, limit, err := adapter.Timepad(t.Context(), 10)

	if err != nil || enabled || limit != 10 {
		t.Fatalf("missing settings: got %v, %d, %v", enabled, limit, err)
	}
}

func TestOnlineConfAdapterEventsLimitBounds(t *testing.T) {

	for value, want := range map[int64]int{3: 3, 30: 30, 0: 10, 31: 10, -1: 10} {
		adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{ints: map[string]int64{"matching.timepad_events_limit": value}})

		if _, got, err := adapter.Timepad(t.Context(), 10); err != nil || got != want {
			t.Errorf("EventsLimit(%d) = %d, want %d", value, got, want)
		}
	}
}

func TestOnlineConfAdapterTimepadFlag(t *testing.T) {

	adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{flags: map[string]bool{"matching.timepad_enabled": true}})

	if enabled, _, err := adapter.Timepad(t.Context(), 10); err != nil || !enabled {
		t.Fatal("flag from snapshot must be used")
	}
}

func TestOnlineConfAdapterTimepadV2(t *testing.T) {

	for name, flags := range map[string]map[string]bool{
		"missing":  nil,
		"disabled": {"matching.timepad_v2": false},
		"enabled":  {"matching.timepad_v2": true},
	} {
		adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{flags: flags})
		enabled, err := adapter.TimepadV2(t.Context(), 10)

		if err != nil || enabled != (name == "enabled") {
			t.Errorf("%s: got %v, %v", name, enabled, err)
		}
	}
}
