package model

type Event struct {
	EventID string
	UserID  int64
	Payload EventPayload
}

type EventPayload interface {
	isEventPayload()
}

type SuperlikesBalanceUpdated struct {
	Balance int64
	Version int64
}

func (SuperlikesBalanceUpdated) isEventPayload() {}

type MatchCreated struct {
	MatchID        int64
	CreationReason MatchCreationReason
}

func (MatchCreated) isEventPayload() {}

type SuperlikesBalanceChange struct {
	UserID  int64
	Balance SuperlikesBalance
}
