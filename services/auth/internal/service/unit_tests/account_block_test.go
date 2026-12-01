package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/auth/internal/auth"
	"dating-app/services/auth/internal/model"
	. "dating-app/services/auth/internal/service"
	"go.uber.org/mock/gomock"
)

func TestBlockUser(t *testing.T) {

	failure := errors.New("database error")

	for _, tc := range []struct {
		name                        string
		actor, target               int64
		admin                       bool
		adminErr, blockErr, wantErr error
	}{
		{name: "blocked", actor: 7, target: 42, admin: true},
		{name: "invalid actor", actor: 0, target: 42, wantErr: model.ErrInvalidAccountRequest},
		{name: "invalid target", actor: 7, target: 0, wantErr: model.ErrInvalidAccountRequest},
		{name: "not admin", actor: 7, target: 42, wantErr: model.ErrAccountAdminRequired},
		{name: "check failed", actor: 7, target: 42, adminErr: failure, wantErr: failure},
		{name: "missing user", actor: 7, target: 42, admin: true, blockErr: model.ErrNotFound, wantErr: model.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			users := NewMockUserRepository(ctrl)
			sessions := NewMockSessionRepository(ctrl)

			if tc.actor > 0 && tc.target > 0 {

				check := users.EXPECT().IsAdmin(gomock.Any(), tc.actor).Return(tc.admin, tc.adminErr)

				if tc.admin && tc.adminErr == nil {
					block := users.EXPECT().BlockUser(gomock.Any(), tc.target).After(check).Return(tc.blockErr)
					if tc.blockErr == nil {
						sessions.EXPECT().RevokeAll(gomock.Any(), tc.target).After(block).Return(nil)
					}
				}
			}

			err := NewAuthService(users, nil, sessions, nil, nil, time.Hour).BlockUser(context.Background(), tc.actor, tc.target)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want=%v", err, tc.wantErr)
			}
		})
	}
}

func TestRefreshBlockedAccount(t *testing.T) {

	ctrl := gomock.NewController(t)
	users, sessions := NewMockUserRepository(ctrl), NewMockSessionRepository(ctrl)
	session := &model.Session{ID: "session", UserID: 42, ExpiresAt: time.Now().Add(time.Hour)}
	sessions.EXPECT().GetByTokenHash(gomock.Any(), auth.HashToken("refresh")).Return(session, nil)
	users.EXPECT().GetUserByID(gomock.Any(), int64(42)).Return(&model.User{ID: 42, IsDisabled: true}, nil)
	tokens, err := NewAuthService(users, nil, sessions, nil, nil, time.Hour).Refresh(context.Background(), "refresh")

	if !errors.Is(err, model.ErrAccountBlocked) || tokens != (model.Tokens{}) {
		t.Fatalf("tokens=%+v err=%v", tokens, err)
	}
}
