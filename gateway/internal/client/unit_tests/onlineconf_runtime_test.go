package client_test

import (
	"encoding/json"
	"slices"
	"testing"

	"dating-app/gateway/internal/client"
	"dating-app/gateway/internal/model"
	"dating-app/gateway/internal/validate"
)

type stubRuntimeConfig struct {
	ints  map[string]int64
	jsons map[string]string
}

func (s stubRuntimeConfig) Int(key string) (int64, bool) {
	v, ok := s.ints[key]
	return v, ok
}

func (s stubRuntimeConfig) JSON(key string, dst any) bool {
	raw, ok := s.jsons[key]
	return ok && json.Unmarshal([]byte(raw), dst) == nil
}

func (s stubRuntimeConfig) ClientValues(int64) (int64, map[string]bool, map[string]json.RawMessage) {
	return 7, map[string]bool{"matching.timepad_enabled": true}, map[string]json.RawMessage{"profile.max_photos": json.RawMessage("6")}
}

func TestRuntimeSettingsMaxPhotos(t *testing.T) {
	for value, want := range map[int64]int64{3: 3, 20: 20, 0: model.MaxPhotos, 21: model.MaxPhotos} {
		s := client.NewRuntimeSettings(stubRuntimeConfig{ints: map[string]int64{"profile.max_photos": value}})
		if got := s.MaxPhotos(); got != want {
			t.Errorf("MaxPhotos(%d) = %d, want %d", value, got, want)
		}
	}
	if got := client.NewRuntimeSettings(stubRuntimeConfig{}).MaxPhotos(); got != model.MaxPhotos {
		t.Errorf("no setting: MaxPhotos() = %d, want %d", got, model.MaxPhotos)
	}
}

func TestRuntimeSettingsPhotoPolicy(t *testing.T) {
	valid := `{"max_file_size_mb":3,"allowed_mime_types":["image/jpeg"]}`
	p := client.NewRuntimeSettings(stubRuntimeConfig{jsons: map[string]string{"profile.photo_upload_policy": valid}}).PhotoPolicy()
	if p.MaxFileSizeMB != 3 || !slices.Equal(p.AllowedMimeTypes, []string{"image/jpeg"}) {
		t.Fatalf("valid policy must be used: %+v", p)
	}

	for _, invalid := range []string{
		`{"max_file_size_mb":50,"allowed_mime_types":["image/jpeg"]}`,
		`{"max_file_size_mb":3,"allowed_mime_types":["image/gif"]}`,
		`{"max_file_size_mb":3,"allowed_mime_types":[]}`,
		`[1]`,
	} {
		p := client.NewRuntimeSettings(stubRuntimeConfig{jsons: map[string]string{"profile.photo_upload_policy": invalid}}).PhotoPolicy()
		def := validate.DefaultPhotoPolicy()
		if p.MaxFileSizeMB != def.MaxFileSizeMB || !slices.Equal(p.AllowedMimeTypes, def.AllowedMimeTypes) {
			t.Errorf("invalid policy %s must fall back to defaults, got %+v", invalid, p)
		}
	}
}

func TestRuntimeSettingsClientSettings(t *testing.T) {
	got := client.NewRuntimeSettings(stubRuntimeConfig{}).ClientSettings(10)
	if got.Revision != 7 || !got.Flags["matching.timepad_enabled"] || string(got.Config["profile.max_photos"]) != "6" {
		t.Fatalf("unexpected client settings: %+v", got)
	}
}
