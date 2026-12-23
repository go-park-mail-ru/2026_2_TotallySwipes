package dto

import (
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/validate"
	"strings"
)

// AuthResponse - ответ логина и регистрации; непустой Missing ведёт клиента на онбординг
//
//easyjson:json
type AuthResponse struct {
	UserID  int64    `json:"user_id"`
	Missing []string `json:"missing"`
}

//easyjson:json
type CSRFResponse struct {
	CSRFToken string `json:"csrf_token"`
}

func NewAuthResponse(res model.AuthResult) AuthResponse {
	missing := res.Missing
	if missing == nil {
		missing = []string{}
	}
	return AuthResponse{UserID: res.UserID, Missing: missing}
}

//easyjson:json
type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *RegisterRequest) Normalize() {
	r.Email = normalizeEmail(r.Email)
}

// Validate собирает ошибки по всем полям; вызывать после Normalize
func (r RegisterRequest) Validate() map[string]string {
	errs := make(map[string]string)
	addErr(errs, "email", validate.ValidateEmail(r.Email))
	addErr(errs, "password", validate.ValidatePassword(r.Password))
	return errs
}

func (r RegisterRequest) ToModel() model.RegisterInput {
	return model.RegisterInput{Email: r.Email, Password: r.Password}
}

//easyjson:json
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r *LoginRequest) Normalize() {
	r.Email = normalizeEmail(r.Email)
}

func (r LoginRequest) Validate() map[string]string {
	errs := make(map[string]string)
	addErr(errs, "email", validate.ValidateEmail(r.Email))
	addErr(errs, "password", validate.ValidateLoginPassword(r.Password))
	return errs
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func addErr(errs map[string]string, field string, err error) {
	if err != nil {
		errs[field] = err.Error()
	}
}
