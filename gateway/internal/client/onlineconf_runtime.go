package client

import (
	"dating-app/gateway/internal/model"
	"dating-app/gateway/internal/validate"
	"encoding/json"
	"slices"
)

const (
	maxPhotosKey   = "profile.max_photos"
	photoPolicyKey = "profile.photo_upload_policy"
)

type RuntimeConfig interface {
	Int(key string) (int64, bool)
	JSON(key string, dst any) bool
	ClientValues(userID int64) (int64, map[string]bool, map[string]json.RawMessage)
}

// RuntimeSettings отдаёт настройки из кеша OnlineConf в памяти gateway
type RuntimeSettings struct {
	config RuntimeConfig
}

func NewRuntimeSettings(config RuntimeConfig) *RuntimeSettings {
	return &RuntimeSettings{config: config}
}

func (s *RuntimeSettings) ClientSettings(userID int64) model.ClientSettings {
	revision, flags, config := s.config.ClientValues(userID)
	return model.ClientSettings{Revision: revision, Flags: flags, Config: config}
}

// MaxPhotos - profile.max_photos, без настройки или вне 1..PhotoOrderMaxLen - model.MaxPhotos
func (s *RuntimeSettings) MaxPhotos() int64 {
	v, ok := s.config.Int(maxPhotosKey)
	if !ok || v < 1 || v > validate.PhotoOrderMaxLen {
		return model.MaxPhotos
	}
	return v
}

// PhotoPolicy - profile.photo_upload_policy; может только ужесточать встроенные ограничения
func (s *RuntimeSettings) PhotoPolicy() model.PhotoPolicy {
	var p model.PhotoPolicy
	if !s.config.JSON(photoPolicyKey, &p) || !validPhotoPolicy(p) {
		return validate.DefaultPhotoPolicy()
	}
	return p
}

func validPhotoPolicy(p model.PhotoPolicy) bool {
	if p.MaxFileSizeMB < 1 || p.MaxFileSizeMB > validate.PhotoMaxSize>>20 || len(p.AllowedMimeTypes) == 0 {
		return false
	}
	for _, mime := range p.AllowedMimeTypes {
		if !slices.Contains(validate.PhotoContentTypes, mime) {
			return false
		}
	}
	return true
}
