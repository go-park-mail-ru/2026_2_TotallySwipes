package dto

import (
	"dating-app/gateway/internal/model"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ReportPage содержит страницу жалоб, ожидающих рассмотрения.
type ReportPage struct {
	Items      []Report `json:"items"`
	NextCursor *string  `json:"next_cursor"`
}

// Report описывает жалобу в ответе административной ручки.
type Report struct {
	ID             int64      `json:"id"`
	AuthorID       int64      `json:"author_id"`
	ReportedUserID int64      `json:"reported_user_id"`
	Reason         string     `json:"reason"`
	Text           string     `json:"text"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	ReviewedBy     *int64     `json:"reviewed_by"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	ReviewComment  *string    `json:"review_comment"`
}

func ParseReportsQuery(values url.Values) (model.ReportsQuery, map[string]string) {

	query := model.ReportsQuery{Limit: model.ReportsDefaultLimit}
	errs := make(map[string]string)

	if value, ok := singleParam(values, "limit", errs); ok {

		limit, err := strconv.Atoi(value)

		if err != nil || limit < 1 || limit > model.ReportsMaxLimit {
			errs["limit"] = fmt.Sprintf("limit должен быть целым числом от 1 до %d", model.ReportsMaxLimit)
		} else {
			query.Limit = limit
		}
	}

	if value, ok := singleParam(values, "cursor", errs); ok {

		if value == "" {
			errs["cursor"] = "cursor не должен быть пустым"
		} else {
			query.Cursor = &value
		}
	}

	return query, errs
}

func NewReportPage(page *model.ReportPage) ReportPage {

	result := ReportPage{
		Items:      make([]Report, 0, len(page.Items)),
		NextCursor: page.NextCursor,
	}

	for _, report := range page.Items {

		result.Items = append(result.Items, Report{
			ID:             report.ID,
			AuthorID:       report.AuthorID,
			ReportedUserID: report.ReportedUserID,
			Reason:         report.Reason,
			Text:           report.Text,
			Status:         report.Status,
			CreatedAt:      report.CreatedAt,
			ReviewedBy:     report.ReviewedBy,
			ReviewedAt:     report.ReviewedAt,
			ReviewComment:  report.ReviewComment,
		})
	}

	return result
}

type ReportRequest struct {
	TargetUserID int64  `json:"target_user_id"`
	Text         string `json:"text"`
}

func (r ReportRequest) Validate(userID int64) map[string]string {

	errs := make(map[string]string)

	if r.TargetUserID <= 0 {
		errs["target_user_id"] = "Идентификатор пользователя должен быть положительным"
	} else if r.TargetUserID == userID {
		errs["target_user_id"] = "Нельзя отправить жалобу на себя"
	}

	if !utf8.ValidString(r.Text) || strings.TrimSpace(r.Text) == "" {
		errs["text"] = "Текст жалобы не должен быть пустым"
	} else if utf8.RuneCountInString(r.Text) > model.MaxReportTextLength {
		errs["text"] = "Текст жалобы не должен превышать 10000 символов"
	}

	return errs
}
