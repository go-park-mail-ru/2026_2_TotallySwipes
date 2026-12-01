package client_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"dating-app/pkg/onlineconf"
	"dating-app/services/profile/internal/client"
	"dating-app/services/profile/internal/model"
)

type stubConfig map[string]int64

func (s stubConfig) Get(_ context.Context, keys ...string) (*onlineconf.Snapshot, error) {
	entries := make(map[string]*onlineconf.Entry)
	for _, key := range keys {
		if value, ok := s[key]; ok {
			entries[key] = &onlineconf.Entry{Kind: "config", ValueType: "number", Value: json.RawMessage(strconv.FormatInt(value, 10))}
		}
	}
	return &onlineconf.Snapshot{Entries: entries}, nil
}

func TestOnlineConfMaxPhotos(t *testing.T) {
	cases := []struct {
		name string
		cfg  stubConfig
		want int
	}{
		{"нет настройки", stubConfig{}, model.MaxPhotos},
		{"из OnlineConf", stubConfig{"profile.max_photos": 3}, 3},
		{"верхняя граница", stubConfig{"profile.max_photos": 20}, 20},
		{"ноль вне диапазона", stubConfig{"profile.max_photos": 0}, model.MaxPhotos},
		{"больше границы", stubConfig{"profile.max_photos": 21}, model.MaxPhotos},
	}
	for _, tc := range cases {
		if got, err := client.NewOnlineConf(tc.cfg).MaxPhotos(t.Context()); err != nil || got != tc.want {
			t.Errorf("%s: MaxPhotos() = %d, want %d", tc.name, got, tc.want)
		}
	}
}
