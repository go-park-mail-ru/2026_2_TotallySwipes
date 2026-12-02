package model

import "errors"

var (
	ErrNotFound              = errors.New("not found")
	ErrEmailAlreadyExists    = errors.New("email already exists")
	ErrPasswordTooLong       = errors.New("password too long")
	ErrInvalidCredentials    = errors.New("invalid credentials")
	ErrAccountBlocked        = errors.New("account blocked")
	ErrAccountAdminRequired  = errors.New("account admin required")
	ErrInvalidAccountRequest = errors.New("invalid account request")
	ErrInvalidSession        = errors.New("invalid session")
	ErrSessionRevoked        = errors.New("session revoked")
	// ErrSessionNotOpened означает, что аккаунт создан, но сессия не открыта.
	ErrSessionNotOpened = errors.New("account created, session not opened")
)
