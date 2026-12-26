package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	. "dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"

	"github.com/gorilla/mux"
)

type fakeMatchService struct {
	availability *model.MeetupAvailability
	matched      *model.MatchedProfile
	targetID     int64
	page         *model.MatchPage
	err          error
	userID       int64
	limit        int
	cursor       *int64
	filter       model.MatchFilter
	matchID      int64
	summary      *model.MatchSummary
}

func (f *fakeMatchService) GetMeetupAvailability(_ context.Context, userID, matchID int64) (*model.MeetupAvailability, error) {
	f.userID, f.matchID = userID, matchID
	return f.availability, f.err
}

func (f *fakeMatchService) GetSummary(_ context.Context, userID int64) (*model.MatchSummary, error) {
	f.userID = userID
	return f.summary, f.err
}

func (f *fakeMatchService) MarkSeen(_ context.Context, userID, matchID int64) error {
	f.userID, f.matchID = userID, matchID
	return f.err
}

func (f *fakeMatchService) GetMatches(_ context.Context, userID int64, limit int, cursor *int64, filter model.MatchFilter) (*model.MatchPage, error) {
	f.userID, f.limit, f.cursor, f.filter = userID, limit, cursor, filter
	return f.page, f.err
}

func TestMatchHandlerList(t *testing.T) {
	name, age, url, compatibility := "Anna", 25, "https://media.example/cats/anna.jpg", 0.87
	created := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	next, cursor := int64(4), int64(9)
	chatID := int64(456)

	t.Run("ok", func(t *testing.T) {
		svc := &fakeMatchService{page: &model.MatchPage{
			Items: []model.Match{
				{ID: 5, ChatID: &chatID, UserID: 8, Name: &name, Age: &age, MainPhotoURL: &url, Compatibility: &compatibility, IsNew: true, CanMeetup: true, CreatedAt: created},
				{ID: 4, UserID: 9},
			},
			Total:      12,
			NextCursor: &next,
		}}
		rec := httptest.NewRecorder()
		NewMatchHandler(svc).List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches?limit=2&cursor=9", nil), 7)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if svc.userID != 7 || svc.limit != 2 || !reflect.DeepEqual(svc.cursor, &cursor) {
			t.Fatalf("service got user=%d limit=%d cursor=%v", svc.userID, svc.limit, svc.cursor)
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"next_cursor": float64(4),
			"total":       float64(12),
			"items": []any{
				map[string]any{"match_id": float64(5), "chat_id": "456", "user_id": float64(8), "name": "Anna", "age": float64(25),
					"photo_url": url, "compatibility": 0.87, "is_new": true, "can_meetup": true, "partner_finished": false, "created_at": "2026-10-18T12:00:00Z"},
				map[string]any{"match_id": float64(4), "chat_id": nil, "user_id": float64(9), "name": nil, "age": nil,
					"photo_url": nil, "compatibility": nil, "is_new": false, "can_meetup": false, "partner_finished": false, "created_at": "0001-01-01T00:00:00Z"},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("body = %v, want %v", got, want)
		}
	})

	t.Run("empty with default limit", func(t *testing.T) {
		svc := &fakeMatchService{page: &model.MatchPage{}}
		rec := httptest.NewRecorder()
		NewMatchHandler(svc).List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches", nil), 7)
		if svc.limit != model.MatchesDefaultLimit || svc.cursor != nil || !reflect.DeepEqual(svc.filter, model.MatchFilter{}) {
			t.Fatalf("service got limit=%d cursor=%v filter=%+v", svc.limit, svc.cursor, svc.filter)
		}
		if rec.Code != http.StatusOK || rec.Body.String() != `{"items":[],"total":0,"next_cursor":null}` {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
	})

	for _, tc := range []struct {
		name   string
		target string
		err    error
		status int
	}{
		{"bad limit", "/api/v1/matches?limit=0", nil, http.StatusBadRequest},
		{"limit too big", "/api/v1/matches?limit=49", nil, http.StatusBadRequest},
		{"bad cursor", "/api/v1/matches?cursor=x", nil, http.StatusBadRequest},
		{"invalid request", "/api/v1/matches", model.ErrInvalidMatchesRequest, http.StatusBadRequest},
		{"internal error", "/api/v1/matches", context.DeadlineExceeded, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewMatchHandler(&fakeMatchService{err: tc.err}).List(rec, httptest.NewRequest(http.MethodGet, tc.target, nil), 7)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.status, rec.Body)
			}
		})
	}
}

func TestMatchHandlerListFilters(t *testing.T) {

	name := "ал"
	ageFrom, ageTo := 25, 27
	sex := model.SearchSexMale

	for _, tc := range []struct {
		query string
		want  model.MatchFilter
	}{
		{"name=%20%D0%B0%D0%BB%20&age_from=25&age_to=27&sex=male", model.MatchFilter{Name: &name, AgeFrom: &ageFrom, AgeTo: &ageTo, Sex: &sex}},
		{"sex=all", model.MatchFilter{}},
		{"name=%20%20", model.MatchFilter{}},
		{"name=%D0%B0%D0%BB&sex=all", model.MatchFilter{Name: &name}},
	} {
		t.Run(tc.query, func(t *testing.T) {

			svc := &fakeMatchService{page: &model.MatchPage{}}
			rec := httptest.NewRecorder()
			NewMatchHandler(svc).List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches?"+tc.query, nil), 7)

			if rec.Code != http.StatusOK || svc.userID != 7 || !reflect.DeepEqual(svc.filter, tc.want) {
				t.Fatalf("status=%d user=%d filter=%+v want=%+v body=%s", rec.Code, svc.userID, svc.filter, tc.want, rec.Body)
			}
		})
	}
}

func TestMatchHandlerListInvalidFilters(t *testing.T) {

	for _, tc := range []struct {
		query string
		field string
	}{
		{"age_from=17", "age_from"},
		{"age_to=101", "age_to"},
		{"age_from=30&age_to=20", "age_to"},
		{"age_from=abc", "age_from"},
		{"sex=other", "sex"},
		{"name=a&name=b", "name"},
		{"age_from=20&age_from=25", "age_from"},
		{"age_to=25&age_to=30", "age_to"},
		{"sex=male&sex=female", "sex"},
	} {
		t.Run(tc.query, func(t *testing.T) {

			svc := &fakeMatchService{}
			rec := httptest.NewRecorder()
			NewMatchHandler(svc).List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches?"+tc.query, nil), 7)

			if rec.Code != http.StatusBadRequest || svc.userID != 0 {
				t.Fatalf("status=%d user=%d body=%s", rec.Code, svc.userID, rec.Body)
			}

			var body struct {
				Error struct {
					Code   string            `json:"code"`
					Fields map[string]string `json:"fields"`
				} `json:"error"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if body.Error.Code != "VALIDATION_ERROR" || body.Error.Fields[tc.field] == "" {
				t.Fatalf("unexpected error: %s", rec.Body)
			}
		})
	}
}

func TestMatchHandlerMarkSeen(t *testing.T) {
	for _, tc := range []struct {
		name        string
		target      string
		err         error
		status      int
		wantMatchID int64
	}{
		{"ok", "/api/v1/matches/15/seen", nil, http.StatusNoContent, 15},
		{"bad id", "/api/v1/matches/abc/seen", nil, http.StatusBadRequest, 0},
		{"zero id", "/api/v1/matches/0/seen", nil, http.StatusBadRequest, 0},
		{"not found", "/api/v1/matches/15/seen", model.ErrMatchNotFound, http.StatusNotFound, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeMatchService{err: tc.err}
			h := NewMatchHandler(svc)
			r := mux.NewRouter()
			r.HandleFunc("/api/v1/matches/{match_id}/seen", func(w http.ResponseWriter, req *http.Request) { h.MarkSeen(w, req, 7) })
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.target, nil))
			if rec.Code != tc.status || svc.matchID != tc.wantMatchID {
				t.Fatalf("status = %d, match id = %d; want %d, %d; body = %s", rec.Code, svc.matchID, tc.status, tc.wantMatchID, rec.Body)
			}
		})
	}
}

func TestMatchHandlerSummary(t *testing.T) {
	for _, tc := range []struct {
		name    string
		summary *model.MatchSummary
		err     error
		status  int
		want    string
	}{
		{"has new", &model.MatchSummary{Total: 12, New: 3}, nil, http.StatusOK, `{"total":12,"new_count":3,"has_new":true}`},
		{"all seen", &model.MatchSummary{Total: 12}, nil, http.StatusOK, `{"total":12,"new_count":0,"has_new":false}`},
		{"no matches", &model.MatchSummary{}, nil, http.StatusOK, `{"total":0,"new_count":0,"has_new":false}`},
		{"internal error", nil, context.DeadlineExceeded, http.StatusInternalServerError, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeMatchService{summary: tc.summary, err: tc.err}
			rec := httptest.NewRecorder()
			NewMatchHandler(svc).Summary(rec, httptest.NewRequest(http.MethodGet, "/api/v1/matches/summary", nil), 7)
			if rec.Code != tc.status || svc.userID != 7 || (tc.want != "" && rec.Body.String() != tc.want) {
				t.Fatalf("status = %d, user = %d, body = %s", rec.Code, svc.userID, rec.Body)
			}
		})
	}
}

func (f *fakeMatchService) GetMatchedProfile(_ context.Context, viewerID, targetID int64) (*model.MatchedProfile, error) {

	f.userID, f.targetID = viewerID, targetID
	return f.matched, f.err
}

func matchedProfileRouter(svc *fakeMatchService) http.Handler {

	h := NewMatchHandler(svc)
	r := mux.NewRouter()
	r.Handle("/profiles/{user_id}", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h.GetMatchedProfile(w, req, 7)
	})).Methods(http.MethodGet)
	return r
}

func TestMatchHandler_GetMatchedProfile(t *testing.T) {
	compatibility, about := 0.87, "Люблю велосипед"
	matched := &model.MatchedProfile{MatchID: 15, Item: model.FeedItem{
		UserID: 8, Name: "Даша", Age: 24, DatingGoal: model.DatingGoalRelationship, Compatibility: &compatibility,
		AboutMe: &about, Tags: []string{"books"}, Photos: []model.FeedPhoto{{ID: 3, URL: "https://media.example/cats/a.jpg"}}, LikedMe: true,
	}}
	for _, tc := range []struct {
		name       string
		target     string
		matched    *model.MatchedProfile
		err        error
		status     int
		wantTarget int64
	}{
		{"ok", "/profiles/8", matched, nil, http.StatusOK, 8},
		{"bad id", "/profiles/abc", nil, nil, http.StatusBadRequest, 0},
		{"zero id", "/profiles/0", nil, nil, http.StatusBadRequest, 0},
		{"no match", "/profiles/9", nil, model.ErrProfileNotFound, http.StatusNotFound, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeMatchService{matched: tc.matched, err: tc.err}
			rec, body := serve(t, matchedProfileRouter(svc), httptest.NewRequest(http.MethodGet, tc.target, nil))
			if rec.Code != tc.status || svc.targetID != tc.wantTarget || (tc.wantTarget != 0 && svc.userID != 7) {
				t.Fatalf("status = %d, viewer = %d, target = %d; body = %s", rec.Code, svc.userID, svc.targetID, rec.Body)
			}
			if tc.status != http.StatusOK {
				return
			}
			want := map[string]any{
				"city":     nil,
				"match_id": float64(15), "user_id": float64(8), "name": "Даша", "age": float64(24), "dating_goal": "relationship",
				"compatibility": 0.87, "about_me": about, "education": nil, "work": nil, "smoking": nil, "alcohol": nil, "height": nil,
				"tags": []any{"books"}, "photos": []any{map[string]any{"id": float64(3), "url": "https://media.example/cats/a.jpg"}}, "liked_me": true,
			}
			if !reflect.DeepEqual(body, want) {
				t.Fatalf("body = %v, want %v", body, want)
			}
		})
	}
}
