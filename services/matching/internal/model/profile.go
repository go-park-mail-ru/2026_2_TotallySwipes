package model

import "time"

type DatingGoal string
type Education string
type Attitude string

// Profile — снимок данных Profile Service для чтения; Matching не изменяет анкеты.
type Profile struct {
	ID         int64
	UserID     int64
	Name       *string
	BirthDate  *time.Time
	Age        *int
	Sex        *string
	DatingGoal *DatingGoal
	AboutMe    *string
	Education  *Education
	Work       *string
	Smoking    *Attitude
	Alcohol    *Attitude
	Height     *int
	Tags       []string
	Photos     []FeedPhoto
	City       *string
	Missing    []string
	Psycho     BigFive
}

type BigFive struct {
	Openness          *float64
	Conscientiousness *float64
	Extraversion      *float64
	Agreeableness     *float64
	Neuroticism       *float64
}

const (
	MinSearchAge = 18
	MaxSearchAge = 100

	SearchSexAll    = "all"
	SearchSexMale   = "male"
	SearchSexFemale = "female"
)

type MatchFilter struct {
	Name    *string
	AgeFrom *int
	AgeTo   *int
	Sex     *string
}

func (f MatchFilter) IsEmpty() bool {
	return f.Name == nil && f.AgeFrom == nil && f.AgeTo == nil && (f.Sex == nil || *f.Sex == SearchSexAll)
}

func (f MatchFilter) Validate() error {

	if f.AgeFrom != nil && (*f.AgeFrom < MinSearchAge || *f.AgeFrom > MaxSearchAge) {
		return ErrInvalidMatchesRequest
	}

	if f.AgeTo != nil && (*f.AgeTo < MinSearchAge || *f.AgeTo > MaxSearchAge) {
		return ErrInvalidMatchesRequest
	}

	if f.AgeFrom != nil && f.AgeTo != nil && *f.AgeFrom > *f.AgeTo {
		return ErrInvalidMatchesRequest
	}

	if f.Sex != nil {

		switch *f.Sex {
		case SearchSexAll, SearchSexMale, SearchSexFemale:
		default:
			return ErrInvalidMatchesRequest
		}
	}

	return nil
}

type SwipeState struct {
	Swiped  bool
	LikedMe bool
}

func AgeAt(birthDate, now time.Time) int {

	age := now.Year() - birthDate.Year()

	if now.Month() < birthDate.Month() || (now.Month() == birthDate.Month() && now.Day() < birthDate.Day()) {
		age--
	}

	return age
}
