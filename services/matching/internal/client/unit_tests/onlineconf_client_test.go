package client

import (
	"testing"

	"dating-app/services/matching/internal/client"
)

type stubRuntimeConfig struct {
	flags map[string]bool
	ints  map[string]int64
}

func (s stubRuntimeConfig) FlagOr(key string, _ int64, def bool) bool {

	if v, ok := s.flags[key]; ok {
		return v
	}

	return def
}

func (s stubRuntimeConfig) IntOr(key string, def int64) int64 {

	if v, ok := s.ints[key]; ok {
		return v
	}

	return def
}

func TestOnlineConfAdapterTimepadDisabledWithoutSnapshot(t *testing.T) {

	adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{})

	if adapter.TimepadEnabled(10) {
		t.Fatal("optional integration must be off without a snapshot")
	}

	if adapter.EventsLimit() != 10 {
		t.Fatalf("default events limit = %d, want 10", adapter.EventsLimit())
	}
}

func TestOnlineConfAdapterEventsLimitBounds(t *testing.T) {

	for value, want := range map[int64]int{3: 3, 30: 30, 0: 10, 31: 10, -1: 10} {
		adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{ints: map[string]int64{"matching.timepad_events_limit": value}})

		if got := adapter.EventsLimit(); got != want {
			t.Errorf("EventsLimit(%d) = %d, want %d", value, got, want)
		}
	}
}

func TestOnlineConfAdapterTimepadFlag(t *testing.T) {

	adapter := client.NewOnlineConfAdapter(stubRuntimeConfig{flags: map[string]bool{"matching.timepad_enabled": true}})

	if !adapter.TimepadEnabled(10) {
		t.Fatal("flag from snapshot must be used")
	}
}
