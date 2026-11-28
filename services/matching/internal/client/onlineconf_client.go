package client

const (
	timepadEnabledKey     = "matching.timepad_enabled"
	timepadEventsLimitKey = "matching.timepad_events_limit"

	defaultEventsLimit = 10
	maxEventsLimit     = 30
)

type RuntimeConfig interface {
	FlagOr(key string, userID int64, def bool) bool
	IntOr(key string, def int64) int64
}

// OnlineConfAdapter отдаёт настройки подбора мест из кеша OnlineConf
type OnlineConfAdapter struct {
	config RuntimeConfig
}

func NewOnlineConfAdapter(config RuntimeConfig) *OnlineConfAdapter {

	return &OnlineConfAdapter{config: config}
}

// TimepadEnabled - без снимка OnlineConf необязательная интеграция выключена
func (a *OnlineConfAdapter) TimepadEnabled(userID int64) bool {

	return a.config.FlagOr(timepadEnabledKey, userID, false)
}

func (a *OnlineConfAdapter) EventsLimit() int {

	limit := a.config.IntOr(timepadEventsLimitKey, defaultEventsLimit)

	if limit < 1 || limit > maxEventsLimit {
		return defaultEventsLimit
	}

	return int(limit)
}
