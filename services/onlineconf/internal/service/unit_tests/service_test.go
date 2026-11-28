package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"dating-app/services/onlineconf/internal/model"
	"dating-app/services/onlineconf/internal/service"
)

// fakeRepo — хранилище в памяти; запоминает, вызывались ли изменяющие методы.
type fakeRepo struct {
	service.Repository // не реализованные методы паникуют — тест сразу покажет лишний вызов
	admins             map[int64]bool
	configs            map[int64]*model.Config
	overrides          map[int64][]model.Override
	history            map[int64]*model.HistoryEntry
	revision           int64
	writes             int
	lastUpdate         *model.ConfigUpdate
	lastAction         string
}

func newRepo() *fakeRepo {
	pct := 10
	return &fakeRepo{
		admins: map[int64]bool{5: true},
		configs: map[int64]*model.Config{
			12: {ID: 12, Scope: "matching", Name: "timepad_enabled", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"),
				RolloutPercent: &pct, RolloutSalt: "k3f9a1", Version: 3},
			13: {ID: 13, Scope: "profile", Name: "max_photos", Kind: "config", ValueType: "number", Value: json.RawMessage("6"),
				Constraints: &model.NumberConstraints{Min: ptr(1.0), Max: ptr(20.0), Integer: true}, Version: 1},
			14: {ID: 14, Scope: "profile", Name: "photo_upload_policy", Kind: "config", ValueType: "json",
				Value: json.RawMessage(`{"max_file_size_mb":5,"allowed_mime_types":["image/jpeg"]}`), Version: 1},
			15: {ID: 15, Scope: "gateway", Name: "some_number", Kind: "config", ValueType: "number", Value: json.RawMessage("3"), Version: 1},
		},
		overrides: map[int64][]model.Override{12: {{UserID: 104, Enabled: true}, {UserID: 230, Enabled: false}}},
		history:   map[int64]*model.HistoryEntry{},
		revision:  42,
	}
}

func ptr[T any](v T) *T { return &v }

func (r *fakeRepo) IsAdmin(_ context.Context, id int64) (bool, error) { return r.admins[id], nil }
func (r *fakeRepo) UserByID(_ context.Context, id int64) (model.UserRef, error) {
	return model.UserRef{UserID: id, Email: "u@x.ru"}, nil
}
func (r *fakeRepo) Revision(context.Context) (int64, error) { return r.revision, nil }
func (r *fakeRepo) GetConfig(_ context.Context, id int64) (*model.Config, error) {
	if c, ok := r.configs[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, model.ErrNotFound
}
func (r *fakeRepo) ListOverrides(_ context.Context, id int64) ([]model.Override, error) {
	return r.overrides[id], nil
}
func (r *fakeRepo) CreateConfig(_ context.Context, _ int64, nc model.NewConfig, salt string) (*model.Config, error) {
	r.writes++
	return &model.Config{ID: 99, Scope: nc.Scope, Name: nc.Name, Kind: nc.Kind, RolloutSalt: salt}, nil
}
func (r *fakeRepo) UpdateConfig(_ context.Context, _, id int64, upd model.ConfigUpdate, action string, _ *int64) (*model.Config, error) {
	r.writes++
	r.lastUpdate, r.lastAction = &upd, action
	return r.configs[id], nil
}
func (r *fakeRepo) GetHistory(_ context.Context, id int64) (*model.HistoryEntry, error) {
	if h, ok := r.history[id]; ok {
		return h, nil
	}
	return nil, model.ErrNotFound
}

var ctx = context.Background()

func TestNonAdminIsRejectedEverywhere(t *testing.T) {
	repo := newRepo()
	svc := service.New(repo, nil)
	const stranger = 77

	checks := map[string]error{}
	_, checks["list"] = svc.ListConfigs(ctx, stranger, model.ListFilter{})
	_, _, checks["get"] = svc.GetConfig(ctx, stranger, 12)
	_, checks["create"] = svc.CreateConfig(ctx, stranger, model.NewConfig{})
	_, checks["update"] = svc.UpdateConfig(ctx, stranger, 13, model.ConfigUpdate{})
	checks["delete"] = svc.DeleteConfig(ctx, stranger, 13, 1)
	_, checks["override"] = svc.SetOverride(ctx, stranger, 12, 1, "", true)
	checks["delete override"] = svc.DeleteOverride(ctx, stranger, 12, 1)
	_, checks["evaluate"] = svc.Evaluate(ctx, stranger, 12, 1)
	_, _, checks["history"] = svc.ListHistory(ctx, stranger, nil, nil, 10)
	_, checks["revert"] = svc.RevertHistory(ctx, stranger, 1, 1)
	_, checks["admins"] = svc.ListAdmins(ctx, stranger)
	_, checks["add admin"] = svc.AddAdmin(ctx, stranger, "a@b.c")
	checks["remove admin"] = svc.RemoveAdmin(ctx, stranger, 5)

	for name, err := range checks {
		if !errors.Is(err, model.ErrNotAdmin) {
			t.Errorf("%s: want ErrNotAdmin, got %v", name, err)
		}
	}
	if repo.writes != 0 {
		t.Fatal("non-admin must not reach the repository writes")
	}
}

func TestUpdateValidation(t *testing.T) {
	svc := service.New(newRepo(), nil)
	cases := []struct {
		name, value string
		id          int64
	}{
		{"not a number", `"six"`, 13},
		{"fraction for integer", `6.5`, 13},
		{"above max", `21`, 13},
		{"broken json", `{`, 14},
		{"unknown mime", `{"max_file_size_mb":5,"allowed_mime_types":["image/gif"]}`, 14},
		{"size above transport cap", `{"max_file_size_mb":10,"allowed_mime_types":["image/jpeg"]}`, 14},
		{"extra field", `{"max_file_size_mb":5,"allowed_mime_types":["image/jpeg"],"x":1}`, 14},
		{"empty mime list", `{"max_file_size_mb":5,"allowed_mime_types":[]}`, 14},
	}
	for _, tc := range cases {
		c, _ := newRepo().GetConfig(ctx, tc.id)
		_, err := svc.UpdateConfig(ctx, 5, tc.id, model.ConfigUpdate{Value: json.RawMessage(tc.value), Constraints: c.Constraints, ExpectedVersion: 1})
		var verr *model.ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("%s: want validation error, got %v", tc.name, err)
		}
	}

	_, err := svc.UpdateConfig(ctx, 5, 15, model.ConfigUpdate{Value: json.RawMessage(`0`), ExpectedVersion: 1})
	if err != nil {
		t.Fatalf("0 without constraints is a valid number: %v", err)
	}
}

func TestFlagRules(t *testing.T) {
	svc := service.New(newRepo(), nil)
	_, err := svc.UpdateConfig(ctx, 5, 12, model.ConfigUpdate{Value: json.RawMessage("true"), RolloutPercent: ptr(101), ExpectedVersion: 3})
	var verr *model.ValidationError
	if !errors.As(err, &verr) || verr.Field != "rollout_percent" {
		t.Fatalf("percent 101 must be rejected, got %v", err)
	}
	if _, err := svc.CreateConfig(ctx, 5, model.NewConfig{Scope: "matching", Name: "x", Kind: "flag", ValueType: "number", Value: json.RawMessage("1"), RolloutPercent: ptr(0)}); !errors.As(err, &verr) {
		t.Fatalf("flag must be bool, got %v", err)
	}
	c, err := svc.CreateConfig(ctx, 5, model.NewConfig{Scope: "matching", Name: "new_flag", Kind: "flag", ValueType: "bool", Value: json.RawMessage("false"), RolloutPercent: ptr(0)})
	if err != nil || len(c.RolloutSalt) != 8 {
		t.Fatalf("flag gets a generated salt: %v %+v", err, c)
	}
}

func TestEvaluateUsesSharedEvaluator(t *testing.T) {
	repo := newRepo()
	svc := service.New(repo, nil)

	cases := map[int64]string{311: "rollout", 412: "outside_rollout", 104: "included", 230: "excluded"}
	for user, reason := range cases {
		res, err := svc.Evaluate(ctx, 5, 12, user)
		if err != nil || res.Result.Reason != reason || res.FlagVersion != 3 || res.ConfigRevision != 42 {
			t.Errorf("user %d: got %+v err=%v, want %s", user, res, err, reason)
		}
	}
	if repo.writes != 0 {
		t.Fatal("evaluate must not write")
	}
	if _, err := svc.Evaluate(ctx, 5, 13, 311); !errors.Is(err, model.ErrNotAFlag) {
		t.Fatalf("config: want ErrNotAFlag, got %v", err)
	}
	if _, err := svc.Evaluate(ctx, 5, 12, 0); err == nil {
		t.Fatal("missing user id must be an error, not a guest")
	}

	repo.configs[12].Value = json.RawMessage("false")
	if res, _ := svc.Evaluate(ctx, 5, 12, 104); res.Result.Reason != "globally_disabled" {
		t.Fatalf("global off must beat include, got %s", res.Result.Reason)
	}
}

func TestRevertIsANewChange(t *testing.T) {
	repo := newRepo()
	repo.history[900] = &model.HistoryEntry{ID: 900, ConfigID: ptr(int64(13)), Action: "update",
		Before: json.RawMessage(`{"value":4}`), After: json.RawMessage(`{"value":6}`)}
	repo.history[901] = &model.HistoryEntry{ID: 901, ConfigID: ptr(int64(13)), Action: "update",
		Before: json.RawMessage(`{"value":40}`), After: json.RawMessage(`{"value":6}`)}
	svc := service.New(repo, nil)

	if _, err := svc.RevertHistory(ctx, 5, 900, 1); err != nil {
		t.Fatal(err)
	}
	if repo.lastAction != "revert" || string(repo.lastUpdate.Value) != "4" {
		t.Fatalf("want revert to 4, got %s %s", repo.lastAction, repo.lastUpdate.Value)
	}

	// Старое значение вне текущих ограничений — откат проходит ту же валидацию.
	var verr *model.ValidationError
	if _, err := svc.RevertHistory(ctx, 5, 901, 1); !errors.As(err, &verr) {
		t.Fatalf("revert must be validated, got %v", err)
	}
}

func TestProductKeysCheckedWithoutConstraints(t *testing.T) {
	svc := service.New(newRepo(), nil)
	var verr *model.ValidationError

	// constraints сняты, но profile.max_photos всё равно 1..20
	for _, value := range []string{`50`, `0`, `6.5`, `6.0`} {
		_, err := svc.UpdateConfig(ctx, 5, 13, model.ConfigUpdate{Value: json.RawMessage(value), ExpectedVersion: 1})
		if !errors.As(err, &verr) || verr.Field != "value" {
			t.Errorf("max_photos %s without constraints: want validation error, got %v", value, err)
		}
	}
	if _, err := svc.UpdateConfig(ctx, 5, 13, model.ConfigUpdate{Value: json.RawMessage(`20`), ExpectedVersion: 1}); err != nil {
		t.Fatalf("max_photos 20 is allowed: %v", err)
	}

	// gateway читает max_file_size_mb в int64
	_, err := svc.UpdateConfig(ctx, 5, 14, model.ConfigUpdate{Value: json.RawMessage(`{"max_file_size_mb":3.0,"allowed_mime_types":["image/jpeg"]}`), ExpectedVersion: 1})
	if !errors.As(err, &verr) {
		t.Fatalf("max_file_size_mb 3.0: want validation error, got %v", err)
	}
}

func TestRevertRequiresVersion(t *testing.T) {
	repo := newRepo()
	repo.history[900] = &model.HistoryEntry{ID: 900, ConfigID: ptr(int64(13)), Action: "update",
		Before: json.RawMessage(`{"value":4}`), After: json.RawMessage(`{"value":6}`)}
	svc := service.New(repo, nil)

	var verr *model.ValidationError
	if _, err := svc.RevertHistory(ctx, 5, 900, 0); !errors.As(err, &verr) || verr.Field != "version" {
		t.Fatalf("revert without version must be rejected, got %v", err)
	}
	if repo.writes != 0 {
		t.Fatal("revert without version must not write")
	}
}

func TestListFilterValidation(t *testing.T) {
	svc := service.New(newRepo(), nil)
	var verr *model.ValidationError

	if _, err := svc.ListConfigs(ctx, 5, model.ListFilter{Scope: "billing"}); !errors.As(err, &verr) || verr.Field != "scope" {
		t.Fatalf("unknown scope: want validation error, got %v", err)
	}
	if _, err := svc.ListConfigs(ctx, 5, model.ListFilter{Kind: "toggle"}); !errors.As(err, &verr) || verr.Field != "kind" {
		t.Fatalf("unknown kind: want validation error, got %v", err)
	}
}
