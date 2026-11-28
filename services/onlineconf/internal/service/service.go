package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"dating-app/pkg/onlineconf"
	"dating-app/services/onlineconf/internal/model"
)

type Repository interface {
	IsAdmin(ctx context.Context, userID int64) (bool, error)
	UserByID(ctx context.Context, userID int64) (model.UserRef, error)
	UserByEmail(ctx context.Context, email string) (model.UserRef, error)
	ListAdmins(ctx context.Context) ([]model.Admin, error)
	AddAdmin(ctx context.Context, actor, userID int64, email string) error
	RemoveAdmin(ctx context.Context, actor, userID int64) error

	Revision(ctx context.Context) (int64, error)
	Snapshot(ctx context.Context) (*model.Snapshot, error)

	ListConfigs(ctx context.Context, f model.ListFilter) ([]model.Config, error)
	GetConfig(ctx context.Context, id int64) (*model.Config, error)
	ListOverrides(ctx context.Context, configID int64) ([]model.Override, error)
	CreateConfig(ctx context.Context, actor int64, nc model.NewConfig, salt string) (*model.Config, error)
	UpdateConfig(ctx context.Context, actor, id int64, upd model.ConfigUpdate, action string, revertedFrom *int64) (*model.Config, error)
	DeleteConfig(ctx context.Context, actor, id int64, expectedVersion int) error
	SetOverride(ctx context.Context, actor, configID int64, user model.UserRef, enabled bool) (*model.Override, error)
	DeleteOverride(ctx context.Context, actor, configID, userID int64) error

	ListHistory(ctx context.Context, configID, beforeID *int64, limit int) ([]model.HistoryEntry, error)
	GetHistory(ctx context.Context, id int64) (*model.HistoryEntry, error)
}

type Service struct {
	repo Repository
	now  func() time.Time

	mu       sync.Mutex
	snapshot *model.Snapshot // последний собранный снимок
}

func New(repo Repository) *Service {

	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

// Snapshot возвращает nil, если known совпадает с текущей revision, иначе весь снимок
func (s *Service) Snapshot(ctx context.Context, known int64) (*model.Snapshot, int64, error) {

	rev, err := s.repo.Revision(ctx)

	if err != nil {
		return nil, 0, fmt.Errorf("read revision: %w", err)
	}

	if known == rev {
		return nil, rev, nil
	}

	s.mu.Lock()
	cached := s.snapshot
	s.mu.Unlock()

	if cached != nil && cached.Revision == rev {
		return cached, rev, nil
	}

	snap, err := s.repo.Snapshot(ctx)

	if err != nil {
		return nil, 0, fmt.Errorf("load snapshot: %w", err)
	}

	s.mu.Lock()

	if s.snapshot == nil || snap.Revision >= s.snapshot.Revision {
		s.snapshot = snap
	}

	s.mu.Unlock()
	return snap, snap.Revision, nil
}

func (s *Service) requireAdmin(ctx context.Context, actor int64) error {

	if actor <= 0 {
		return model.ErrNotAdmin
	}

	ok, err := s.repo.IsAdmin(ctx, actor)

	if err != nil {
		return fmt.Errorf("check admin: %w", err)
	}

	if !ok {
		return model.ErrNotAdmin
	}

	return nil
}

// Me сообщает, админ ли пользователь
func (s *Service) Me(ctx context.Context, actor int64) (bool, model.UserRef, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		if errors.Is(err, model.ErrNotAdmin) {
			return false, model.UserRef{UserID: actor}, nil
		}

		return false, model.UserRef{}, err
	}

	user, err := s.repo.UserByID(ctx, actor)

	if err != nil && !errors.Is(err, model.ErrUserNotFound) {
		return false, model.UserRef{}, err
	}

	return true, user, nil
}

func (s *Service) ListConfigs(ctx context.Context, actor int64, f model.ListFilter) ([]model.Config, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if f.Scope != "" && !slices.Contains(model.Scopes, f.Scope) {
		return nil, model.Invalid("scope", "неизвестный scope")
	}

	if f.Kind != "" && f.Kind != model.KindFlag && f.Kind != model.KindConfig {
		return nil, model.Invalid("kind", "kind — flag или config")
	}

	if utf8.RuneCountInString(f.Query) > model.MaxQueryRunes {
		return nil, model.Invalid("q", "запрос длиннее 100 символов")
	}

	return s.repo.ListConfigs(ctx, f)
}

func (s *Service) GetConfig(ctx context.Context, actor, id int64) (*model.Config, []model.Override, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, nil, err
	}

	c, err := s.repo.GetConfig(ctx, id)

	if err != nil {
		return nil, nil, err
	}

	overrides, err := s.repo.ListOverrides(ctx, id)

	if err != nil {
		return nil, nil, err
	}

	return c, overrides, nil
}

func (s *Service) CreateConfig(ctx context.Context, actor int64, nc model.NewConfig) (*model.Config, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if err := validateScopeName(nc.Scope, nc.Name); err != nil {
		return nil, err
	}

	if err := validateKindType(nc.Kind, nc.ValueType); err != nil {
		return nil, err
	}

	if utf8.RuneCountInString(nc.Description) > model.MaxDescriptionRunes {
		return nil, model.Invalid("description", "описание длиннее 1000 символов")
	}

	if err := validateConfigValue(nc.Scope+"."+nc.Name, nc.Kind, nc.ValueType, nc.Value, nc.RolloutPercent, nc.Constraints); err != nil {
		return nil, err
	}

	var salt string

	if nc.Kind == model.KindFlag {
		salt = newSalt()
	}

	return s.repo.CreateConfig(ctx, actor, nc, salt)
}

func (s *Service) UpdateConfig(ctx context.Context, actor, id int64, upd model.ConfigUpdate) (*model.Config, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if upd.ExpectedVersion <= 0 {
		return nil, model.Invalid("version", "нужна текущая версия настройки")
	}

	current, err := s.repo.GetConfig(ctx, id)

	if err != nil {
		return nil, err
	}

	if utf8.RuneCountInString(upd.Description) > model.MaxDescriptionRunes {
		return nil, model.Invalid("description", "описание длиннее 1000 символов")
	}

	if err := validateConfigValue(current.Key(), current.Kind, current.ValueType, upd.Value, upd.RolloutPercent, upd.Constraints); err != nil {
		return nil, err
	}

	return s.repo.UpdateConfig(ctx, actor, id, upd, model.ActionUpdate, nil)
}

func (s *Service) DeleteConfig(ctx context.Context, actor, id int64, expectedVersion int) error {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return err
	}

	if expectedVersion <= 0 {
		return model.Invalid("version", "нужна текущая версия настройки")
	}

	return s.repo.DeleteConfig(ctx, actor, id, expectedVersion)
}

func (s *Service) SetOverride(ctx context.Context, actor, configID, userID int64, email string, enabled bool) (*model.Override, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	var (
		user model.UserRef
		err  error
	)

	switch {
	case userID > 0 && email == "":
		user, err = s.repo.UserByID(ctx, userID)
	case userID <= 0 && email != "":
		user, err = s.repo.UserByEmail(ctx, email)
	default:
		return nil, model.Invalid("user", "укажите email или user_id")
	}
	if err != nil {
		return nil, err
	}

	return s.repo.SetOverride(ctx, actor, configID, user, enabled)
}

func (s *Service) DeleteOverride(ctx context.Context, actor, configID, userID int64) error {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return err
	}

	if userID <= 0 {
		return model.Invalid("user_id", "ID — положительное целое число")
	}

	return s.repo.DeleteOverride(ctx, actor, configID, userID)
}

// Evaluate считает флаг для пользователя по сохранённой версии, ничего не пишет
func (s *Service) Evaluate(ctx context.Context, actor, configID, userID int64) (*model.EvaluateResult, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if userID <= 0 {
		return nil, model.Invalid("user_id", "ID — положительное целое число")
	}

	rev, err := s.repo.Revision(ctx)

	if err != nil {
		return nil, err
	}

	c, err := s.repo.GetConfig(ctx, configID)

	if err != nil {
		return nil, err
	}

	if c.Kind != model.KindFlag {
		return nil, model.ErrNotAFlag
	}

	overrides, err := s.repo.ListOverrides(ctx, configID)

	if err != nil {
		return nil, err
	}

	return &model.EvaluateResult{
		UserID:         userID,
		Result:         onlineconf.Evaluate(toFlag(c, overrides), userID),
		FlagVersion:    c.Version,
		ConfigRevision: rev,
		EvaluatedAt:    s.now(),
	}, nil
}

func toFlag(c *model.Config, overrides []model.Override) onlineconf.Flag {

	var enabled bool
	_ = json.Unmarshal(c.Value, &enabled)
	f := onlineconf.Flag{Scope: c.Scope, Name: c.Name, Enabled: enabled, RolloutSalt: c.RolloutSalt}

	if c.RolloutPercent != nil {
		f.RolloutPercent = *c.RolloutPercent
	}

	for _, o := range overrides {
		if o.Enabled {
			f.Include = append(f.Include, o.UserID)
		} else {
			f.Exclude = append(f.Exclude, o.UserID)
		}
	}

	slices.Sort(f.Include)
	slices.Sort(f.Exclude)
	return f
}

func (s *Service) ListHistory(ctx context.Context, actor int64, configID, beforeID *int64, limit int) ([]model.HistoryEntry, *int64, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, nil, err
	}

	if limit <= 0 || limit > model.HistoryMaxLimit {
		limit = model.HistoryDefaultLimit
	}

	items, err := s.repo.ListHistory(ctx, configID, beforeID, limit+1)

	if err != nil {
		return nil, nil, err
	}

	var next *int64

	if len(items) > limit {
		items = items[:limit]
		id := items[len(items)-1].ID
		next = &id
	}

	return items, next, nil
}

// RevertHistory возвращает поля из before записи истории новым изменением
func (s *Service) RevertHistory(ctx context.Context, actor, historyID int64, expectedVersion int) (*model.Config, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if expectedVersion <= 0 {
		return nil, model.Invalid("version", "нужна текущая версия настройки")
	}

	h, err := s.repo.GetHistory(ctx, historyID)

	if err != nil {
		return nil, err
	}

	if h.ConfigID == nil || (h.Action != model.ActionUpdate && h.Action != model.ActionRevert) || len(h.Before) == 0 {
		return nil, model.ErrNotRevertible
	}

	current, err := s.repo.GetConfig(ctx, *h.ConfigID)

	if err != nil {
		return nil, err
	}

	upd := model.ConfigUpdate{
		Value: current.Value, RolloutPercent: current.RolloutPercent, Constraints: current.Constraints,
		ClientVisible: current.ClientVisible, Description: current.Description, ExpectedVersion: expectedVersion,
	}

	var before map[string]json.RawMessage

	if err := json.Unmarshal(h.Before, &before); err != nil {
		return nil, model.ErrNotRevertible
	}

	for k, raw := range before {
		var err error

		switch k {
		case "value":
			upd.Value = raw
		case "rollout_percent":
			upd.RolloutPercent = nil

			if string(raw) != "null" {
				var p int
				err = json.Unmarshal(raw, &p)
				upd.RolloutPercent = &p
			}
		case "constraints":
			upd.Constraints = nil

			if string(raw) != "null" {
				upd.Constraints = &model.NumberConstraints{}
				err = json.Unmarshal(raw, upd.Constraints)
			}
		case "client_visible":
			err = json.Unmarshal(raw, &upd.ClientVisible)
		case "description":
			err = json.Unmarshal(raw, &upd.Description)
		}
		if err != nil {
			return nil, model.ErrNotRevertible
		}
	}

	if err := validateConfigValue(current.Key(), current.Kind, current.ValueType, upd.Value, upd.RolloutPercent, upd.Constraints); err != nil {
		return nil, err
	}

	return s.repo.UpdateConfig(ctx, actor, current.ID, upd, model.ActionRevert, &h.ID)
}

func (s *Service) ListAdmins(ctx context.Context, actor int64) ([]model.Admin, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	return s.repo.ListAdmins(ctx)
}

func (s *Service) AddAdmin(ctx context.Context, actor int64, email string) (*model.Admin, error) {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return nil, err
	}

	if email == "" {
		return nil, model.Invalid("email", "укажите email")
	}

	user, err := s.repo.UserByEmail(ctx, email)

	if err != nil {
		return nil, err
	}

	if err := s.repo.AddAdmin(ctx, actor, user.UserID, user.Email); err != nil {
		return nil, err
	}

	granter, _ := s.repo.UserByID(ctx, actor)
	return &model.Admin{UserID: user.UserID, Email: user.Email, GrantedBy: &granter, CreatedAt: s.now()}, nil
}

func (s *Service) RemoveAdmin(ctx context.Context, actor, userID int64) error {

	if err := s.requireAdmin(ctx, actor); err != nil {
		return err
	}

	return s.repo.RemoveAdmin(ctx, actor, userID)
}

const saltAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// newSalt - случайная соль [a-z0-9]{8}
func newSalt() string {

	b := make([]byte, 8)
	_, _ = rand.Read(b)

	for i := range b {
		b[i] = saltAlphabet[int(b[i])%len(saltAlphabet)]
	}

	return string(b)
}
