// Package client - обращения сервиса анкет к другим сервисам.
package client

import (
	"context"

	"dating-app/pkg/onlineconf"
	"dating-app/services/profile/internal/model"
)

const (
	maxPhotosKey   = "profile.max_photos"
	maxPhotosLimit = 20
)

type RuntimeConfig interface {
	Get(ctx context.Context, keys ...string) (*onlineconf.Snapshot, error)
}

// OnlineConf отдаёт настройки анкеты из кеша OnlineConf; реализует service.PhotoLimits.
type OnlineConf struct {
	config RuntimeConfig
}

func NewOnlineConf(config RuntimeConfig) *OnlineConf {
	return &OnlineConf{config: config}
}

// MaxPhotos - profile.max_photos, без настройки или вне 1..20 - model.MaxPhotos
func (o *OnlineConf) MaxPhotos(ctx context.Context) (int, error) {
	snap, err := o.config.Get(ctx, maxPhotosKey)
	if err != nil {
		return 0, err
	}
	v, ok := snap.Int(maxPhotosKey)
	if !ok || v < 1 || v > maxPhotosLimit {
		return model.MaxPhotos, nil
	}
	return int(v), nil
}
