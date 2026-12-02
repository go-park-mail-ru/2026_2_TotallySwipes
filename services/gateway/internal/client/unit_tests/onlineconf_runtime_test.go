package client_test

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"dating-app/pkg/onlineconf"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/validate"
)

type stubRuntimeConfig struct {
	ints  map[string]int64
	jsons map[string]string
}

func (s stubRuntimeConfig) Get(context.Context, ...string) (*onlineconf.Snapshot, error) {
	entries := make(map[string]*onlineconf.Entry)
	for key, value := range s.ints {
		entries[key] = &onlineconf.Entry{Kind: "config", ValueType: "number", Value: json.RawMessage(strconv.FormatInt(value, 10))}
	}
	for key, value := range s.jsons {
		entries[key] = &onlineconf.Entry{Kind: "config", Value: json.RawMessage(value)}
	}
	return &onlineconf.Snapshot{Entries: entries}, nil
}

func (s stubRuntimeConfig) ClientValues(context.Context, int64) (int64, map[string]bool, map[string]json.RawMessage, error) {
	return 7, map[string]bool{"matching.timepad_enabled": true}, map[string]json.RawMessage{"profile.max_photos": json.RawMessage("6")}, nil
}

func TestRuntimeSettingsMaxPhotos(t *testing.T) {
	for value, want := range map[int64]int64{3: 3, 20: 20, 0: model.MaxPhotos, 21: model.MaxPhotos} {
		s := client.NewRuntimeSettings(stubRuntimeConfig{ints: map[string]int64{"profile.max_photos": value}})
		if _, got, err := s.PhotoSettings(t.Context()); err != nil || got != want {
			t.Errorf("MaxPhotos(%d) = %d, want %d", value, got, want)
		}
	}
	if _, got, err := client.NewRuntimeSettings(stubRuntimeConfig{}).PhotoSettings(t.Context()); err != nil || got != model.MaxPhotos {
		t.Errorf("no setting: MaxPhotos() = %d, want %d", got, model.MaxPhotos)
	}
}

func TestRuntimeSettingsPhotoPolicy(t *testing.T) {
	valid := `{"max_file_size_mb":3,"allowed_mime_types":["image/jpeg"]}`
	p, _, err := client.NewRuntimeSettings(stubRuntimeConfig{jsons: map[string]string{"profile.photo_upload_policy": valid}}).PhotoSettings(t.Context())
	if err != nil || p.MaxFileSizeMB != 3 || !slices.Equal(p.AllowedMimeTypes, []string{"image/jpeg"}) {
		t.Fatalf("valid policy must be used: %+v", p)
	}

	for _, invalid := range []string{
		`{"max_file_size_mb":50,"allowed_mime_types":["image/jpeg"]}`,
		`{"max_file_size_mb":3,"allowed_mime_types":["image/gif"]}`,
		`{"max_file_size_mb":3,"allowed_mime_types":[]}`,
		`[1]`,
	} {
		p, _, err := client.NewRuntimeSettings(stubRuntimeConfig{jsons: map[string]string{"profile.photo_upload_policy": invalid}}).PhotoSettings(t.Context())
		def := validate.DefaultPhotoPolicy()
		if err != nil || p.MaxFileSizeMB != def.MaxFileSizeMB || !slices.Equal(p.AllowedMimeTypes, def.AllowedMimeTypes) {
			t.Errorf("invalid policy %s must fall back to defaults, got %+v", invalid, p)
		}
	}
}

func TestRuntimeSettingsClientSettings(t *testing.T) {
	got, err := client.NewRuntimeSettings(stubRuntimeConfig{}).ClientSettings(t.Context(), 10)
	if err != nil || got.Revision != 7 || !got.Flags["matching.timepad_enabled"] || string(got.Config["profile.max_photos"]) != "6" {
		t.Fatalf("unexpected client settings: %+v", got)
	}
}
