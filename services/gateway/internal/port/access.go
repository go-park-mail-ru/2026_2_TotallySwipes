package port

import "context"

// AccessChecker проверяет доступ пользователя по состоянию аккаунта и сессии.
type AccessChecker interface {
	CheckAccess(ctx context.Context, userID int64, sessionID string) error
}
