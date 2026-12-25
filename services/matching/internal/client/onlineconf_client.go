package client

import (
	"context"

	"dating-app/pkg/onlineconf"
)

const (
	timepadEnabledKey     = "matching.timepad_enabled"
	timepadEventsLimitKey = "matching.timepad_events_limit"
	timepadV2Key          = "matching.timepad_v2"

	defaultEventsLimit = 10
	maxEventsLimit     = 30
)

type RuntimeConfig interface {
	Get(ctx context.Context, keys ...string) (*onlineconf.Snapshot, error)
}

// OnlineConfAdapter отдаёт настройки подбора мест из кеша OnlineConf
type OnlineConfAdapter struct {
	config RuntimeConfig
}

func NewOnlineConfAdapter(config RuntimeConfig) *OnlineConfAdapter {

	return &OnlineConfAdapter{config: config}
}

func (a *OnlineConfAdapter) Timepad(ctx context.Context, userID int64) (bool, int, error) {

	snap, err := a.config.Get(ctx, timepadEnabledKey, timepadEventsLimitKey)

	if err != nil {
		return false, 0, err
	}

	limit := snap.IntOr(timepadEventsLimitKey, defaultEventsLimit)

	if limit < 1 || limit > maxEventsLimit {
		limit = defaultEventsLimit
	}

	return snap.FlagOr(timepadEnabledKey, userID, false), int(limit), nil
}

// TimepadV2 сообщает, искать ли мероприятия для пользователя через новый API
func (a *OnlineConfAdapter) TimepadV2(ctx context.Context, userID int64) (bool, error) {

	snap, err := a.config.Get(ctx, timepadV2Key)

	if err != nil {
		return false, err
	}

	return snap.FlagOr(timepadV2Key, userID, false), nil
}
