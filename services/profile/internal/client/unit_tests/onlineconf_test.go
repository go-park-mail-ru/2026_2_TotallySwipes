package client_test

import (
	"testing"

	"dating-app/internal/model"
	"dating-app/services/profile/internal/client"
)

type stubConfig map[string]int64

func (s stubConfig) Int(key string) (int64, bool) {
	v, ok := s[key]
	return v, ok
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
		if got := client.NewOnlineConf(tc.cfg).MaxPhotos(); got != tc.want {
			t.Errorf("%s: MaxPhotos() = %d, want %d", tc.name, got, tc.want)
		}
	}
}
