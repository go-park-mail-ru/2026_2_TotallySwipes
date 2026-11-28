// Package client - обращения сервиса анкет к другим сервисам.
package client

import "dating-app/internal/model"

const (
	maxPhotosKey   = "profile.max_photos"
	maxPhotosLimit = 20
)

type RuntimeConfig interface {
	Int(key string) (int64, bool)
}

// OnlineConf отдаёт настройки анкеты из кеша OnlineConf; реализует service.PhotoLimits.
type OnlineConf struct {
	config RuntimeConfig
}

func NewOnlineConf(config RuntimeConfig) *OnlineConf {
	return &OnlineConf{config: config}
}

// MaxPhotos - profile.max_photos, без настройки или вне 1..20 - model.MaxPhotos
func (o *OnlineConf) MaxPhotos() int {
	v, ok := o.config.Int(maxPhotosKey)
	if !ok || v < 1 || v > maxPhotosLimit {
		return model.MaxPhotos
	}
	return int(v)
}
