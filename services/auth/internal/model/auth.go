package model

import (
	"time"
)

type RegisterInput struct {
	Email    string
	Password string
}

type Tokens struct {
	Access           string
	AccessExpiresAt  time.Time
	Refresh          string
	RefreshExpiresAt time.Time
}

type AuthResult struct {
	UserID  int64
	Missing []string
	Tokens  Tokens
}

// NewProfileMissing - обязательные поля, которых не хватает пустой анкете нового пользователя,
// в порядке онбординга. Совпадает с тем, что сервис анкет вернёт в Missing для пустой анкеты.
func NewProfileMissing() []string {
	return []string{"name", "birth_date", "sex", "dating_goal", "search_filter", "photos"}
}
