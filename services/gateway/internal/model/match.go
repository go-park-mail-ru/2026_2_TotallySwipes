package model

import "time"

const (
	MatchesDefaultLimit = 12
	MatchesMaxLimit     = 48
)

type MatchSummary struct {
	Total int
	New   int
}

type MeetupAvailability struct {
	CanMeetup bool
}

type MatchPage struct {
	Items      []Match
	Total      int
	NextCursor *int64
}

type MatchFilter struct {
	Name    *string
	AgeFrom *int
	AgeTo   *int
	Sex     *SearchSex
}

type Match struct {
	ID              int64
	ChatID          *int64
	UserID          int64
	Name            *string
	BirthDate       *time.Time
	Age             *int
	PhotoKey        *string
	MainPhotoURL    *string
	Psycho          BigFive
	Compatibility   *float64
	IsNew           bool
	PartnerFinished bool
	CanMeetup       bool
	CreatedAt       time.Time
}
