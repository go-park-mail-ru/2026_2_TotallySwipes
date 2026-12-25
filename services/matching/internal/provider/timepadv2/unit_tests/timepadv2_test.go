package timepadv2_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/provider/timepadv2"
)

// at возвращает московское время через d от текущего момента в формате API
func at(d time.Duration) string {

	return time.Now().In(time.FixedZone("MSK", 3*60*60)).Add(d).Format(time.DateTime)
}

const citiesBody = `{"cities":[{"id":1,"title":"Королевский"},{"id":3118538,"title":"Королев"}]}`

// serve поднимает API, отдающий страницы событий по порядку, и запоминает их запросы
func serve(t *testing.T, pages ...string) (*timepadv2.Provider, *[]url.Values) {

	t.Helper()
	queries := &[]url.Values{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/dictionaries/filters-cities" {
			_, _ = w.Write([]byte(citiesBody))
			return
		}

		*queries = append(*queries, r.URL.Query())
		_, _ = w.Write([]byte(pages[min(len(*queries), len(pages))-1]))
	}))
	t.Cleanup(srv.Close)

	return timepadv2.NewProvider(srv.Client(), srv.URL, nil), queries
}

func query(city string) *model.EventQuery {

	limit := 10
	categories := []int64{374, 460}
	// это раньше, чем через 12 часов, поэтому провайдер сдвинет начало поиска
	from := time.Now()

	return &model.EventQuery{City: &city, Limit: &limit, CategoryIDs: &categories, StartsAtMin: &from}
}

func TestGetEvents(t *testing.T) {

	expected := at(24 * time.Hour)

	provider, queries := serve(t, `{"data":{"total":5,"events":[{
		"id":7,"name":"Квиз","shareLink":"https://t.timepad.ru/event/share/7/","poster":"https://ucare.timepad.ru/x/",
		"address":{"city":"Королев","formattedAddress":"ул. Примерная, 1"},
		"categories":[{"id":374,"name":"Кино"}],
		"sessions":[
			{"startDate":"`+at(-48*time.Hour)+`","isRegistrationOpened":true},
			{"startDate":"`+at(11*time.Hour)+`","isRegistrationOpened":true},
			{"startDate":"`+at(72*time.Hour)+`","isRegistrationOpened":true},
			{"startDate":"`+expected+`","isRegistrationOpened":true},
			{"startDate":"`+at(13*time.Hour)+`","isRegistrationOpened":false}
		]},
		{"id":8,"name":"Давняя выставка","sessions":[{"startDate":"`+at(-48*time.Hour)+`","isRegistrationOpened":true}]}
	]}}`)

	page, err := provider.GetEvents(context.Background(), query("  Королёв "))

	if err != nil {
		t.Fatal(err)
	}

	q := (*queries)[0]
	want := map[string]string{
		"cityId":             "3118538",
		"registrationOpened": "1",
		"limit":              "10",
	}

	for key, value := range want {
		if q.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, q.Get(key), value)
		}
	}

	start, startErr := time.Parse(time.RFC3339, q.Get("startDate"))
	end, endErr := time.Parse(time.RFC3339, q.Get("endDate"))

	if startErr != nil || endErr != nil {
		t.Fatalf("dates: %v, %v", startErr, endErr)
	}

	if got := start.Format(time.DateTime); got < at(12*time.Hour-time.Minute) || got > at(12*time.Hour) {
		t.Errorf("startDate = %s, want now+12h", got)
	}

	if end.Sub(start) != 14*24*time.Hour {
		t.Errorf("window = %s", end.Sub(start))
	}

	if !slices.Equal(q["categoryIds[]"], []string{"374", "460"}) {
		t.Errorf("categoryIds[] = %q", q["categoryIds[]"])
	}

	if page.Total != 5 || len(page.Events) != 1 {
		t.Fatalf("page = %+v", page)
	}

	got := page.Events[0]

	if got.StartsAt.Format(time.DateTime) != expected {
		t.Errorf("StartsAt = %v", got.StartsAt)
	}

	if got.ID != 7 || got.URL != "https://t.timepad.ru/event/share/7/" || got.ImageURL == nil ||
		got.Location.Address == nil || len(got.Categories) != 1 {
		t.Errorf("event = %+v", got)
	}
}

func TestGetEventsKeepsLaterStart(t *testing.T) {

	provider, queries := serve(t, `{"data":{"events":[]}}`)
	search := query("Королев")
	later := time.Now().Add(5 * 24 * time.Hour)
	search.StartsAtMin = &later
	before := at(5*24*time.Hour - time.Minute)

	if _, err := provider.GetEvents(context.Background(), search); err != nil {
		t.Fatal(err)
	}

	start, err := time.Parse(time.RFC3339, (*queries)[0].Get("startDate"))

	if err != nil {
		t.Fatal(err)
	}

	if got := start.Format(time.DateTime); got < before || got > at(5*24*time.Hour) {
		t.Errorf("startDate = %s, want StartsAtMin", got)
	}
}

func TestGetEventsFollowsCursor(t *testing.T) {

	provider, queries := serve(t,
		`{"data":{"events":[{"id":1,"sessions":[]}],"offset":[1797955200000,"4338139"]}}`,
		`{"data":{"events":[{"id":2,"sessions":[{"startDate":"`+at(24*time.Hour)+`","isRegistrationOpened":true}]}]}}`,
	)

	page, err := provider.GetEvents(context.Background(), query("Королев"))

	if err != nil {
		t.Fatal(err)
	}

	if len(*queries) != 2 || !slices.Equal((*queries)[1]["offset[]"], []string{"1797955200000", "4338139"}) {
		t.Fatalf("queries = %v", *queries)
	}

	if len(page.Events) != 1 || page.Events[0].ID != 2 {
		t.Fatalf("events = %+v", page.Events)
	}
}

func TestGetEventsUnknownCity(t *testing.T) {

	provider, queries := serve(t, `{}`)

	page, err := provider.GetEvents(context.Background(), query("Корол"))

	if err != nil {
		t.Fatal(err)
	}

	if len(page.Events) != 0 || len(*queries) != 0 {
		t.Fatalf("events = %+v, queries = %v", page.Events, *queries)
	}
}

func TestGetEventsStatusError(t *testing.T) {

	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	_, err := timepadv2.NewProvider(srv.Client(), srv.URL, nil).GetEvents(context.Background(), query("Москва"))

	if !errors.Is(err, model.ErrTimepadStatusCode) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetEventsCityRequest(t *testing.T) {

	var got url.Values

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"cities":[]}`))
	}))
	t.Cleanup(srv.Close)

	_, err := timepadv2.NewProvider(srv.Client(), srv.URL, nil).GetEvents(context.Background(), query(" Орёл "))

	if err != nil {
		t.Fatal(err)
	}

	if got.Get("countryId") != "3159" || got.Get("name") != "орел" {
		t.Errorf("city query = %v", got)
	}
}

func TestGetEventsEventsStatusError(t *testing.T) {

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/dictionaries/filters-cities" {
			_, _ = w.Write([]byte(citiesBody))
			return
		}

		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	_, err := timepadv2.NewProvider(srv.Client(), srv.URL, nil).GetEvents(context.Background(), query("Королев"))

	if !errors.Is(err, model.ErrTimepadStatusCode) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetEventsTimeout(t *testing.T) {

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		// отвечаем только после того, как клиент перестанет ждать
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	client := srv.Client()
	client.Timeout = 50 * time.Millisecond

	_, err := timepadv2.NewProvider(client, srv.URL, nil).GetEvents(context.Background(), query("Королев"))

	if !errors.Is(err, model.ErrTimepadTimeout) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetEventsStopsAfterThreePages(t *testing.T) {

	// на каждой странице есть курсор, но нет ни одного подходящего события
	provider, queries := serve(t, `{"data":{"events":[{"id":1,"sessions":[]}],"offset":[1797955200000,"4338139"]}}`)

	page, err := provider.GetEvents(context.Background(), query("Королев"))

	if err != nil {
		t.Fatal(err)
	}

	if len(*queries) != 3 || len(page.Events) != 0 {
		t.Fatalf("requests = %d, events = %+v", len(*queries), page.Events)
	}
}

type fakeCache struct {
	ids map[string]int64
	err error
}

func (c *fakeCache) GetCityID(_ context.Context, countryID, name string) (int64, bool, error) {

	id, found := c.ids[countryID+":"+name]

	return id, found, c.err
}

func (c *fakeCache) SaveCityID(_ context.Context, countryID, name string, id int64) error {

	if c.err == nil {
		c.ids[countryID+":"+name] = id
	}

	return c.err
}

func TestGetEventsCityCache(t *testing.T) {

	for _, tc := range []struct {
		name         string
		cache        *fakeCache
		city         string
		cityRequests int
		cached       int
	}{
		{"second search uses cache", &fakeCache{ids: map[string]int64{}}, "Королёв", 1, 1},
		{"unknown city is not cached", &fakeCache{ids: map[string]int64{}}, "Корол", 2, 0},
		{"broken cache falls back to API", &fakeCache{ids: map[string]int64{}, err: errors.New("redis down")}, "Королев", 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {

			cityRequests := 0

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

				if r.URL.Path == "/dictionaries/filters-cities" {
					cityRequests++
					_, _ = w.Write([]byte(citiesBody))
					return
				}

				_, _ = w.Write([]byte(`{"data":{"events":[]}}`))
			}))
			t.Cleanup(srv.Close)

			provider := timepadv2.NewProvider(srv.Client(), srv.URL, tc.cache)

			for range 2 {
				if _, err := provider.GetEvents(context.Background(), query(tc.city)); err != nil {
					t.Fatal(err)
				}
			}

			if cityRequests != tc.cityRequests || len(tc.cache.ids) != tc.cached {
				t.Errorf("city requests = %d, cache = %v", cityRequests, tc.cache.ids)
			}
		})
	}
}
