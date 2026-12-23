package service_test

import (
	"context"
	"dating-app/services/onlineconf/internal/model"
	"dating-app/services/onlineconf/internal/service"
	"encoding/json"
	"errors"
	"go.uber.org/mock/gomock"
	"testing"
)

var errRepoFailure = errors.New("repository unavailable")

func TestMeAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, _, err := svc.Me(ctx, 5)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestListConfigsAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.ListConfigs(ctx, 5, model.ListFilter{})
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestGetConfigAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, _, err := svc.GetConfig(ctx, 5, 12)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestCreateConfigAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.CreateConfig(ctx, 5, model.NewConfig{})
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestUpdateConfigAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.UpdateConfig(ctx, 5, 12, model.ConfigUpdate{})
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestDeleteConfigAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	err := svc.DeleteConfig(ctx, 5, 12, 3)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestSetOverrideAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.SetOverride(ctx, 5, 12, 7, "", true)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestDeleteOverrideAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	err := svc.DeleteOverride(ctx, 5, 12, 7)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestEvaluateAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.Evaluate(ctx, 5, 12, 7)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestListHistoryAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, _, err := svc.ListHistory(ctx, 5, nil, nil, 2)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestRevertHistoryAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.RevertHistory(ctx, 5, 90, 3)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestListAdminsAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.ListAdmins(ctx, 5)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestAddAdminAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	_, err := svc.AddAdmin(ctx, 5, "user@example.com")
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}
func TestRemoveAdminAdminLookupFailure(t *testing.T) {
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(false, errRepoFailure)
	svc := service.New(repo, nil)
	err := svc.RemoveAdmin(ctx, 5, 7)
	if !errors.Is(err, errRepoFailure) {
		t.Fatal(err)
	}
}

func TestSnapshotDelegatesFilter(t *testing.T) {
	ctx := context.Background()
	reader := NewMockSnapshotReader(gomock.NewController(t))
	snap := &model.Snapshot{Revision: 9}
	reader.EXPECT().Get(ctx, []string{"matching.test"}, false).Return(snap, nil)
	got, err := service.New(nil, reader).Snapshot(ctx, []string{"matching.test"}, false)
	if err != nil || got != snap {
		t.Fatalf("%v %v", got, err)
	}
}
func TestMeMissingUserAndFailures(t *testing.T) {
	for _, remote := range []error{nil, model.ErrUserNotFound, errRepoFailure} {
		ctx := context.Background()
		repo := NewMockRepository(gomock.NewController(t))
		repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
		user := model.UserRef{UserID: 5, Email: "admin@example.com"}
		repo.EXPECT().UserByID(ctx, int64(5)).Return(user, remote)
		admin, got, err := service.New(repo, nil).Me(ctx, 5)
		if remote == errRepoFailure {
			if !errors.Is(err, remote) || admin {
				t.Fatalf("%v %v", admin, err)
			}
		} else if err != nil || !admin || got != user {
			t.Fatalf("%v %v %v", admin, got, err)
		}
	}
}
func TestGetConfigRepositoryFailures(t *testing.T) {
	for _, name := range []string{"config", "overrides", "success"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			config := &model.Config{ID: 12}
			var remote error
			if name == "config" {
				remote = errRepoFailure
			}
			repo.EXPECT().GetConfig(ctx, int64(12)).Return(config, remote)
			if remote == nil {
				if name == "overrides" {
					remote = errRepoFailure
				}
				repo.EXPECT().ListOverrides(ctx, int64(12)).Return([]model.Override{{UserID: 7}}, remote)
			}
			got, overrides, err := service.New(repo, nil).GetConfig(ctx, 5, 12)
			if !errors.Is(err, remote) {
				t.Fatal(err)
			}
			if err == nil && (got != config || len(overrides) != 1 || overrides[0].UserID != 7) {
				t.Fatalf("%v %v", got, overrides)
			}
		})
	}
}
func TestOverrideUserResolution(t *testing.T) {
	for _, name := range []string{"id", "email", "user failure", "write failure", "both identifiers", "no identifier"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			id := int64(7)
			email := ""
			if name == "email" {
				id = 0
				email = "user@example.com"
			}
			if name == "both identifiers" {
				email = "user@example.com"
			}
			if name == "no identifier" {
				id = 0
			}
			user := model.UserRef{UserID: 7, Email: "user@example.com"}
			var want error
			invalid := name == "both identifiers" || name == "no identifier"
			if !invalid {
				if name == "user failure" {
					want = errRepoFailure
				}
				if id > 0 {
					repo.EXPECT().UserByID(ctx, id).Return(user, want)
				} else {
					repo.EXPECT().UserByEmail(ctx, email).Return(user, want)
				}
				if want == nil {
					if name == "write failure" {
						want = errRepoFailure
					}
					repo.EXPECT().SetOverride(ctx, int64(5), int64(12), user, true).Return(&model.Override{UserID: 7, Enabled: true}, want)
				}
			}
			got, err := service.New(repo, nil).SetOverride(ctx, 5, 12, id, email, true)
			if invalid {
				var v *model.ValidationError
				if !errors.As(err, &v) || v.Field != "user" {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err == nil && (got.UserID != 7 || !got.Enabled) {
				t.Fatal(got)
			}
		})
	}
}
func TestHistoryPaginationAndFailure(t *testing.T) {
	for _, name := range []string{"page", "last page", "default limit", "database error"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			limit, wantLimit := 2, 3
			items := []model.HistoryEntry{{ID: 90}, {ID: 80}}
			if name == "page" {
				items = append(items, model.HistoryEntry{ID: 70})
			}
			if name == "default limit" {
				limit = 0
				wantLimit = 51
			}
			var want error
			if name == "database error" {
				want = errRepoFailure
			}
			repo.EXPECT().ListHistory(ctx, (*int64)(nil), (*int64)(nil), wantLimit).Return(items, want)
			got, next, err := service.New(repo, nil).ListHistory(ctx, 5, nil, nil, limit)
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err != nil {
				return
			}
			if len(got) != 2 {
				t.Fatal(got)
			}
			if name == "page" {
				if next == nil || *next != 80 {
					t.Fatal(next)
				}
			} else if next != nil {
				t.Fatal(next)
			}
		})
	}
}
func TestAdminManagement(t *testing.T) {
	for _, name := range []string{"success", "lookup failure", "write failure"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			user := model.UserRef{UserID: 7, Email: "user@example.com"}
			var want error
			if name == "lookup failure" {
				want = errRepoFailure
			}
			repo.EXPECT().UserByEmail(ctx, user.Email).Return(user, want)
			if want == nil {
				if name == "write failure" {
					want = errRepoFailure
				}
				repo.EXPECT().AddAdmin(ctx, int64(5), int64(7), user.Email).Return(want)
				if want == nil {
					repo.EXPECT().UserByID(ctx, int64(5)).Return(model.UserRef{UserID: 5}, nil)
				}
			}
			got, err := service.New(repo, nil).AddAdmin(ctx, 5, user.Email)
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
			if err == nil && (got.UserID != 7 || got.GrantedBy.UserID != 5 || got.CreatedAt.IsZero()) {
				t.Fatal(got)
			}
		})
	}
	ctx := context.Background()
	repo := NewMockRepository(gomock.NewController(t))
	repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil).Times(2)
	repo.EXPECT().ListAdmins(ctx).Return([]model.Admin{{UserID: 5}}, nil)
	repo.EXPECT().RemoveAdmin(ctx, int64(5), int64(7)).Return(model.ErrLastAdmin)
	svc := service.New(repo, nil)
	admins, err := svc.ListAdmins(ctx, 5)
	if err != nil || len(admins) != 1 || admins[0].UserID != 5 {
		t.Fatalf("%v %v", admins, err)
	}
	if err := svc.RemoveAdmin(ctx, 5, 7); !errors.Is(err, model.ErrLastAdmin) {
		t.Fatal(err)
	}
}
func TestEvaluateReadFailures(t *testing.T) {
	for _, name := range []string{"revision", "config", "not flag", "overrides"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			var remote error
			if name == "revision" {
				remote = errRepoFailure
			}
			repo.EXPECT().Revision(ctx).Return(int64(9), remote)
			if remote == nil {
				if name == "config" {
					remote = errRepoFailure
				}
				kind := model.KindFlag
				if name == "not flag" {
					kind = model.KindConfig
				}
				repo.EXPECT().GetConfig(ctx, int64(12)).Return(&model.Config{ID: 12, Kind: kind}, remote)
				if remote == nil && kind == model.KindFlag {
					repo.EXPECT().ListOverrides(ctx, int64(12)).Return(nil, errRepoFailure)
				}
			}
			_, err := service.New(repo, nil).Evaluate(ctx, 5, 12, 7)
			want := errRepoFailure
			if name == "not flag" {
				want = model.ErrNotAFlag
			}
			if !errors.Is(err, want) {
				t.Fatal(err)
			}
		})
	}
}
func TestRevertMalformedHistory(t *testing.T) {
	for _, before := range []string{`{`, `{"rollout_percent":"bad"}`, `{"constraints":3}`, `{"client_visible":3}`, `{"description":3}`} {
		t.Run(before, func(t *testing.T) {
			ctx := context.Background()
			repo := NewMockRepository(gomock.NewController(t))
			repo.EXPECT().IsAdmin(ctx, int64(5)).Return(true, nil)
			repo.EXPECT().GetHistory(ctx, int64(90)).Return(&model.HistoryEntry{ID: 90, ConfigID: ptr(int64(12)), Action: model.ActionUpdate, Before: json.RawMessage(before)}, nil)
			repo.EXPECT().GetConfig(ctx, int64(12)).Return(&model.Config{ID: 12, Scope: "gateway", Name: "test", Kind: model.KindConfig, ValueType: model.ValueTypeNumber, Value: json.RawMessage("2")}, nil)
			if _, err := service.New(repo, nil).RevertHistory(ctx, 5, 90, 3); !errors.Is(err, model.ErrNotRevertible) {
				t.Fatal(err)
			}
		})
	}
}
