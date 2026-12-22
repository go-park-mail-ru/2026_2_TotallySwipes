package dto

import (
	"dating-app/services/gateway/internal/model"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// ReportPage содержит страницу жалоб, ожидающих рассмотрения.
//
//easyjson:json
type ReportPage struct {
	Items      []Report `json:"items"`
	NextCursor *int64   `json:"next_cursor"`
}

// Report описывает жалобу в ответе административной ручки.
//
//easyjson:json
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

	page, errs := parsePageQuery(values, model.ReportsDefaultLimit, model.ReportsMaxLimit)

	return model.ReportsQuery{Limit: page.Limit, Cursor: page.Cursor}, errs
}

func NewReportPage(page *model.ReportPage) ReportPage {

	result := ReportPage{
		Items:      make([]Report, 0, len(page.Items)),
		NextCursor: page.NextCursor,
	}

	for _, report := range page.Items {
		result.Items = append(result.Items, NewReport(report))
	}

	return result
}

//easyjson:json
type ReportRequest struct {
	TargetUserID int64              `json:"target_user_id"`
	Text         string             `json:"text"`
	Reason       model.ReportReason `json:"reason"`
}

func (r ReportRequest) Validate(userID int64) map[string]string {

	errs := make(map[string]string)

	if r.TargetUserID <= 0 {
		errs["target_user_id"] = "Идентификатор пользователя должен быть положительным"
	} else if r.TargetUserID == userID {
		errs["target_user_id"] = "Нельзя отправить жалобу на себя"
	}

	if !r.Reason.Valid() {
		errs["reason"] = "Недопустимая причина жалобы"
	}

	if !utf8.ValidString(r.Text) || strings.TrimSpace(r.Text) == "" {
		errs["text"] = "Текст жалобы не должен быть пустым"
	} else if utf8.RuneCountInString(r.Text) > model.MaxReportTextLength {
		errs["text"] = "Текст жалобы не должен превышать 10000 символов"
	}

	return errs
}

func NewReport(report model.Report) Report {
	return Report{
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
	}
}

//easyjson:json
type ReviewReportRequest struct {
	Status    string  `json:"status"`
	BlockUser bool    `json:"block_user"`
	Comment   *string `json:"comment"`
}

func (r ReviewReportRequest) Validate() map[string]string {

	errs := make(map[string]string)

	if r.Status != "resolved" && r.Status != "rejected" {
		errs["status"] = "Допустимые статусы: resolved, rejected"
	}

	if r.BlockUser && r.Status != "resolved" {
		errs["block_user"] = "Блокировка разрешена только при подтверждении жалобы"
	}

	if r.Comment != nil && (!utf8.ValidString(*r.Comment) || utf8.RuneCountInString(*r.Comment) > model.MaxReportReviewCommentLength) {
		errs["comment"] = "Комментарий не должен превышать 1000 символов"
	}

	return errs
}
