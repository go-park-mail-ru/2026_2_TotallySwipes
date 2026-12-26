package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	. "dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"

	"github.com/gorilla/mux"
)

func TestMatchHandlerMeetupAvailability(t *testing.T) {

	for _, tc := range []struct {
		name      string
		matchID   string
		result    *model.MeetupAvailability
		err       error
		status    int
		body      string
		wantMatch int64
	}{
		{name: "same city", matchID: "123", result: &model.MeetupAvailability{CanMeetup: true}, status: http.StatusOK, body: `{"can_meetup":true}`, wantMatch: 123},
		{name: "different or missing city", matchID: "123", result: &model.MeetupAvailability{}, status: http.StatusOK, body: `{"can_meetup":false}`, wantMatch: 123},
		{name: "not a number", matchID: "abc", status: http.StatusBadRequest},
		{name: "zero", matchID: "0", status: http.StatusBadRequest},
		{name: "negative", matchID: "-1", status: http.StatusBadRequest},
		{name: "overflow", matchID: "9223372036854775808", status: http.StatusBadRequest},
		{name: "foreign or unknown match", matchID: "123", err: model.ErrMatchNotFound, status: http.StatusNotFound, wantMatch: 123},
		{name: "missing result", matchID: "123", status: http.StatusInternalServerError, wantMatch: 123},
	} {
		t.Run(tc.name, func(t *testing.T) {

			svc := &fakeMatchService{availability: tc.result, err: tc.err}
			h := NewMatchHandler(svc)
			router := mux.NewRouter()
			router.HandleFunc("/api/v1/matches/{match_id}/meetup-availability", func(w http.ResponseWriter, r *http.Request) {
				h.GetMeetupAvailability(w, r, 7)
			}).Methods(http.MethodGet)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/matches/"+tc.matchID+"/meetup-availability", nil))

			if recorder.Code != tc.status || svc.matchID != tc.wantMatch || tc.wantMatch != 0 && svc.userID != 7 {
				t.Fatalf("status=%d user=%d match=%d body=%s", recorder.Code, svc.userID, svc.matchID, recorder.Body)
			}

			if tc.body != "" && recorder.Body.String() != tc.body {
				t.Fatalf("body=%s; want %s", recorder.Body, tc.body)
			}
		})
	}
}
