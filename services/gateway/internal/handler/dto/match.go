package dto

import (
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/validate"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//easyjson:json
type MeetupAvailabilityResponse struct {
	CanMeetup bool `json:"can_meetup"`
}

func NewMeetupAvailabilityResponse(availability *model.MeetupAvailability) MeetupAvailabilityResponse {
	return MeetupAvailabilityResponse{CanMeetup: availability.CanMeetup}
}

//easyjson:json
type MatchesSummaryResponse struct {
	Total    int  `json:"total"`
	NewCount int  `json:"new_count"`
	HasNew   bool `json:"has_new"`
}

func NewMatchesSummaryResponse(s *model.MatchSummary) MatchesSummaryResponse {
	return MatchesSummaryResponse{Total: s.Total, NewCount: s.New, HasNew: s.New > 0}
}

//easyjson:json
type MatchesResponse struct {
	Items      []MatchItem `json:"items"`
	Total      int         `json:"total"`
	NextCursor *int64      `json:"next_cursor"`
}

//easyjson:json
type MatchItem struct {
	MatchID         int64     `json:"match_id"`
	ChatID          *string   `json:"chat_id"`
	UserID          int64     `json:"user_id"`
	Name            *string   `json:"name"`
	Age             *int      `json:"age"`
	PhotoURL        *string   `json:"photo_url"`
	Compatibility   *float64  `json:"compatibility"`
	IsNew           bool      `json:"is_new"`
	PartnerFinished bool      `json:"partner_finished"`
	CanMeetup       bool      `json:"can_meetup"`
	CreatedAt       time.Time `json:"created_at"`
}

type MatchesQuery struct {
	PageQuery
	Filter model.MatchFilter
}

func ParseMatchesQuery(q url.Values) (MatchesQuery, map[string]string) {

	page, errs := parsePageQuery(
		q,
		model.MatchesDefaultLimit,
		model.MatchesMaxLimit,
	)

	query := MatchesQuery{PageQuery: page}

	if value, ok := singleParam(q, "name", errs); ok {

		name := strings.TrimSpace(value)

		if name != "" {
			query.Filter.Name = &name
		}
	}

	for _, field := range []struct {
		name string
		dst  **int
	}{
		{name: "age_from", dst: &query.Filter.AgeFrom},
		{name: "age_to", dst: &query.Filter.AgeTo},
	} {

		value, ok := singleParam(q, field.name, errs)

		if !ok {
			continue
		}

		age, err := strconv.Atoi(value)

		if err != nil ||
			age < model.MinSearchAge ||
			age > model.MaxSearchAge {

			errs[field.name] = "возраст должен быть целым числом от 18 до 100"
			continue
		}

		*field.dst = &age
	}

	if query.Filter.AgeFrom != nil && query.Filter.AgeTo != nil {

		if *query.Filter.AgeTo < *query.Filter.AgeFrom {
			errs["age_to"] = "не может быть меньше age_from"
		}
	}

	if value, ok := singleParam(q, "sex", errs); ok {

		if err := validate.ValidateSearchSex(value); err != nil {
			errs["sex"] = "допустимые значения: female, male, all"
		} else if value != string(model.SearchSexAll) {

			sex := model.SearchSex(value)
			query.Filter.Sex = &sex
		}
	}

	return query, errs
}

func NewMatchesResponse(page *model.MatchPage) MatchesResponse {
	resp := MatchesResponse{
		Items:      make([]MatchItem, 0, len(page.Items)),
		Total:      page.Total,
		NextCursor: page.NextCursor,
	}
	for _, m := range page.Items {

		var chatID *string

		if m.ChatID != nil {

			value := strconv.FormatInt(*m.ChatID, 10)
			chatID = &value
		}

		resp.Items = append(resp.Items, MatchItem{
			MatchID:         m.ID,
			ChatID:          chatID,
			UserID:          m.UserID,
			Name:            m.Name,
			Age:             m.Age,
			PhotoURL:        m.MainPhotoURL,
			Compatibility:   m.Compatibility,
			IsNew:           m.IsNew,
			CanMeetup:       m.CanMeetup,
			PartnerFinished: m.PartnerFinished,
			CreatedAt:       m.CreatedAt,
		})
	}
	return resp
}
