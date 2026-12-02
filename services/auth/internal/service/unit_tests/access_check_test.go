package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/auth/internal/model"
	. "dating-app/services/auth/internal/service"
	"go.uber.org/mock/gomock"
)

func TestCheckAccess(t *testing.T) {

	failure := errors.New("storage unavailable")

	for _, tc := range []struct {
		name, sid                             string
		userID                                int64
		blocked, revoked, expired, wrongOwner bool
		userErr, sessionErr, wantErr          error
	}{
		{name: "active", userID: 42, sid: "sid"},
		{name: "invalid user", userID: 0, sid: "sid", wantErr: model.ErrSessionRevoked},
		{name: "missing sid", userID: 42, wantErr: model.ErrSessionRevoked},
		{name: "blocked", userID: 42, sid: "sid", blocked: true, wantErr: model.ErrAccountBlocked},
		{name: "missing user", userID: 42, sid: "sid", userErr: model.ErrNotFound, wantErr: model.ErrSessionRevoked},
		{name: "user storage error", userID: 42, sid: "sid", userErr: failure, wantErr: failure},
		{name: "missing session", userID: 42, sid: "sid", sessionErr: model.ErrNotFound, wantErr: model.ErrSessionRevoked},
		{name: "session storage error", userID: 42, sid: "sid", sessionErr: failure, wantErr: failure},
		{name: "revoked", userID: 42, sid: "sid", revoked: true, wantErr: model.ErrSessionRevoked},
		{name: "expired", userID: 42, sid: "sid", expired: true, wantErr: model.ErrSessionRevoked},
		{name: "wrong owner", userID: 42, sid: "sid", wrongOwner: true, wantErr: model.ErrSessionRevoked},
	} {
		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			users, sessions := NewMockUserRepository(ctrl), NewMockSessionRepository(ctrl)

			if tc.userID > 0 && tc.sid != "" {

				check := users.EXPECT().GetUserByID(gomock.Any(), tc.userID).Return(&model.User{ID: tc.userID, IsDisabled: tc.blocked}, tc.userErr)

				if tc.userErr == nil && !tc.blocked {

					session := &model.Session{ID: tc.sid, UserID: tc.userID, ExpiresAt: time.Now().Add(time.Hour), Revoked: tc.revoked}

					if tc.expired {
						session.ExpiresAt = time.Now().Add(-time.Hour)
					}

					if tc.wrongOwner {
						session.UserID = 99
					}

					sessions.EXPECT().GetByID(gomock.Any(), tc.sid).After(check).Return(session, tc.sessionErr)
				}
			}

			err := NewAuthService(users, nil, sessions, nil, nil, time.Hour).CheckAccess(context.Background(), tc.userID, tc.sid)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v want=%v", err, tc.wantErr)
			}
		})
	}
}
