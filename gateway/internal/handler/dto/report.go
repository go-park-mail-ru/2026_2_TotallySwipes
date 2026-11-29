package dto

import (
	"dating-app/gateway/internal/model"
	"strings"
	"unicode/utf8"
)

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
