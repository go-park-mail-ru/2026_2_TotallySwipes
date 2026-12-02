package client

import (
	"context"
	"dating-app/pkg/onlineconf"
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/validate"
	"encoding/json"
	"slices"
)

const (
	maxPhotosKey   = "profile.max_photos"
	photoPolicyKey = "profile.photo_upload_policy"
)

type RuntimeConfig interface {
	Get(ctx context.Context, keys ...string) (*onlineconf.Snapshot, error)
	ClientValues(ctx context.Context, userID int64) (int64, map[string]bool, map[string]json.RawMessage, error)
}

type RuntimeSettings struct {
	config RuntimeConfig
}

func NewRuntimeSettings(config RuntimeConfig) *RuntimeSettings {
	return &RuntimeSettings{config: config}
}

func (s *RuntimeSettings) ClientSettings(ctx context.Context, userID int64) (model.ClientSettings, error) {
	revision, flags, config, err := s.config.ClientValues(ctx, userID)
	if err != nil {
		return model.ClientSettings{}, err
	}
	return model.ClientSettings{Revision: revision, Flags: flags, Config: config}, nil
}

func (s *RuntimeSettings) PhotoSettings(ctx context.Context) (model.PhotoPolicy, int64, error) {
	snap, err := s.config.Get(ctx, photoPolicyKey, maxPhotosKey)
	if err != nil {
		return model.PhotoPolicy{}, 0, err
	}

	limit := snap.IntOr(maxPhotosKey, model.MaxPhotos)
	if limit < 1 || limit > validate.PhotoOrderMaxLen {
		limit = model.MaxPhotos
	}

	var policy model.PhotoPolicy
	if !snap.JSON(photoPolicyKey, &policy) || !validPhotoPolicy(policy) {
		policy = validate.DefaultPhotoPolicy()
	}
	return policy, limit, nil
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
