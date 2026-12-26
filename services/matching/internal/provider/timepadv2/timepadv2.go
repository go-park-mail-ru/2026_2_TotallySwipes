// Package timepadv2 получает мероприятия из API афиши ontp.timepad.ru.
package timepadv2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dating-app/services/matching/internal/model"
)

const (
	countryID    = "3159"
	searchWindow = 14 * 24 * time.Hour
	// minLead перекрывает разницу поясов с Москвой (до 9 часов), поэтому
	// начавшиеся сеансы не попадают в подбор ни в одном городе России
	minLead = 12 * time.Hour
	// maxPages ограничивает листание, если на странице не нашлось подходящих сеансов
	maxPages = 3
)

// nowZone нужен только чтобы перевести начало поиска в часы, которые понимает API
var nowZone = time.FixedZone("MSK", 3*60*60)

// CityCache хранит найденные идентификаторы городов
type CityCache interface {
	GetCityID(ctx context.Context, countryID, name string) (id int64, found bool, err error)
	SaveCityID(ctx context.Context, countryID, name string, id int64) error
}

type Provider struct {
	client  *http.Client
	baseURL string
	cities  CityCache
}

// NewProvider создаёт провайдер; без кеша (nil) города каждый раз запрашиваются из API
func NewProvider(client *http.Client, baseURL string, cities CityCache) *Provider {

	return &Provider{client: client, baseURL: strings.TrimRight(baseURL, "/"), cities: cities}
}

type citiesResponse struct {
	Cities []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	} `json:"cities"`
}

type eventsResponse struct {
	Data struct {
		Total  int     `json:"total"`
		Events []event `json:"events"`
		// Offset - курсор следующей страницы, в нём есть и числа, и строки
		Offset []json.RawMessage `json:"offset"`
	} `json:"data"`
}

type event struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ShareLink string `json:"shareLink"`
	Poster    string `json:"poster"`

	Address *struct {
		City             string `json:"city"`
		FormattedAddress string `json:"formattedAddress"`
	} `json:"address"`

	Categories []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"categories"`

	Sessions []session `json:"sessions"`
}

type session struct {
	StartDate            string `json:"startDate"`
	IsRegistrationOpened bool   `json:"isRegistrationOpened"`
}

// GetEvents возвращает мероприятия города, у которых есть сеанс с открытой регистрацией,
// начинающийся в течение двух недель от StartsAtMin, но не раньше чем через 12 часов.
// Неизвестный город даёт пустую страницу. Skip не используется: API листается только курсором.
func (p *Provider) GetEvents(ctx context.Context, eventQuery *model.EventQuery) (*model.EventPage, error) {

	page := &model.EventPage{Events: make([]model.TimepadEvent, 0)}

	if eventQuery.City == nil {
		return page, nil
	}

	cityID, found, err := p.cityID(ctx, *eventQuery.City)

	if err != nil {
		return nil, err
	}

	if !found {
		return page, nil
	}

	from := time.Now().Add(minLead)

	if eventQuery.StartsAtMin != nil && eventQuery.StartsAtMin.After(from) {
		from = *eventQuery.StartsAtMin
	}

	from = wallClock(from.In(nowZone))
	to := from.Add(searchWindow)

	query := eventsQuery(cityID, eventQuery, from, to)

	for range maxPages {
		var response eventsResponse

		if err := p.get(ctx, "/events", query, &response); err != nil {
			return nil, err
		}

		page.Total = response.Data.Total

		for _, item := range response.Data.Events {
			if mapped, ok := toModel(item, from, to); ok {
				page.Events = append(page.Events, mapped)
			}
		}

		if len(page.Events) > 0 || len(response.Data.Events) == 0 || len(response.Data.Offset) == 0 {
			break
		}

		query.Del("offset[]")

		for _, value := range response.Data.Offset {
			query.Add("offset[]", cursorValue(value))
		}
	}

	return page, nil
}

// wallClock сохраняет показания часов и отбрасывает пояс. API отдаёт местное время
// города без смещения, а фронтенд берёт часы прямо из строки. Поэтому часы не
// пересчитываем, а время помечаем как UTC.
func wallClock(t time.Time) time.Time {

	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// cityID ищет город в кеше, затем в справочнике. Сбой кеша не мешает поиску,
// ненайденные города не кешируются.
func (p *Provider) cityID(ctx context.Context, city string) (int64, bool, error) {

	name := normalizeCity(city)

	if name == "" {
		return 0, false, nil
	}

	if p.cities != nil {
		id, found, err := p.cities.GetCityID(ctx, countryID, name)

		if err != nil {
			slog.WarnContext(ctx, "read timepad city cache", "error", err)
		} else if found {
			return id, true, nil
		}
	}

	query := url.Values{}
	query.Set("countryId", countryID)
	query.Set("name", name)

	var response citiesResponse

	if err := p.get(ctx, "/dictionaries/filters-cities", query, &response); err != nil {
		return 0, false, err
	}

	// берём только точное совпадение: API находит города и по части названия
	for _, candidate := range response.Cities {
		if normalizeCity(candidate.Title) != name {
			continue
		}

		if p.cities != nil {
			if err := p.cities.SaveCityID(ctx, countryID, name, candidate.ID); err != nil {
				slog.WarnContext(ctx, "save timepad city cache", "error", err)
			}
		}

		return candidate.ID, true, nil
	}

	return 0, false, nil
}

// normalizeCity готовит название к сравнению: API пишет города без ё
func normalizeCity(name string) string {

	name = strings.ToLower(strings.TrimSpace(name))

	return strings.ReplaceAll(name, "ё", "е")
}

func eventsQuery(cityID int64, eventQuery *model.EventQuery, from, to time.Time) url.Values {

	query := url.Values{}
	query.Set("cityId", strconv.FormatInt(cityID, 10))
	query.Set("registrationOpened", "1")
	query.Set("startDate", from.Format(time.RFC3339))
	query.Set("endDate", to.Format(time.RFC3339))

	if eventQuery.Limit != nil {
		query.Set("limit", strconv.Itoa(*eventQuery.Limit))
	}

	// каждую категорию передаём отдельно: список через запятую API молча игнорирует
	if eventQuery.CategoryIDs != nil {
		for _, id := range *eventQuery.CategoryIDs {
			query.Add("categoryIds[]", strconv.FormatInt(id, 10))
		}
	}

	return query
}

func (p *Provider) get(ctx context.Context, path string, query url.Values, dst any) error {

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+path+"?"+query.Encode(), nil)

	if err != nil {
		return fmt.Errorf("create timepad request: %w", err)
	}

	request.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(request)

	if err != nil {
		return requestError(ctx, "call timepad "+path, err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d: %w", path, resp.StatusCode, model.ErrTimepadStatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return requestError(ctx, "decode timepad "+path, err)
	}

	return nil
}

// toModel переводит событие в нашу модель. Датой события становится ближайший сеанс
// с открытой регистрацией в промежутке от from до to; если такого нет, возвращает false.
// Поле computed.startDate из ответа не используется: там дата самого первого сеанса,
// она может быть давно в прошлом.
func toModel(item event, from, to time.Time) (model.TimepadEvent, bool) {

	var startsAt time.Time

	for _, s := range item.Sessions {
		start, err := time.Parse(time.DateTime, s.StartDate)

		if err != nil || !s.IsRegistrationOpened || start.Before(from) || start.After(to) {
			continue
		}

		if startsAt.IsZero() || start.Before(startsAt) {
			startsAt = start
		}
	}

	if startsAt.IsZero() {
		return model.TimepadEvent{}, false
	}

	result := model.TimepadEvent{
		ID:         item.ID,
		Name:       item.Name,
		ImageURL:   optionalString(item.Poster),
		URL:        item.ShareLink,
		StartsAt:   startsAt,
		Categories: make([]model.EventCategory, 0, len(item.Categories)),
	}

	if item.Address != nil {
		result.Location.City = item.Address.City
		result.Location.Address = optionalString(item.Address.FormattedAddress)
	}

	for _, category := range item.Categories {
		result.Categories = append(result.Categories, model.EventCategory{ID: category.ID, Name: category.Name})
	}

	return result, true
}

func cursorValue(raw json.RawMessage) string {

	var text string

	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}

	return string(raw)
}

func optionalString(value string) *string {

	value = strings.TrimSpace(value)

	if value == "" {
		return nil
	}

	return &value
}

func requestError(ctx context.Context, op string, err error) error {

	var netErr net.Error

	if !errors.Is(ctx.Err(), context.Canceled) &&
		(errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())) {
		return fmt.Errorf("%s: %w: %w", op, model.ErrTimepadTimeout, err)
	}

	return fmt.Errorf("%s: %w", op, err)
}
