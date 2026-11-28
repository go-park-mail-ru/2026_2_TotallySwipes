// Package postgres хранит настройки в схеме onlineconf; каждое изменение - одна транзакция с записью в историю
package postgres

import (
	"context"
	"database/sql"
	"dating-app/services/onlineconf/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

const uniqueViolationCode = "23505"

type ConfigRepository struct {
	db *sql.DB
}

func NewConfigRepository(db *sql.DB) *ConfigRepository {

	return &ConfigRepository{db: db}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConfig(row scanner) (*model.Config, error) {

	var (
		c           model.Config
		value       []byte
		percent     sql.NullInt32
		constraints []byte
	)

	err := row.Scan(&c.ID, &c.Scope, &c.Name, &c.Kind, &c.ValueType, &value, &percent, &c.RolloutSalt,
		&constraints, &c.ClientVisible, &c.Description, &c.Version, &c.CreatedAt, &c.UpdatedAt,
		&c.UpdatedBy.UserID, &c.UpdatedBy.Email, &c.OverridesCount)

	if err != nil {
		return nil, err
	}

	c.Value = json.RawMessage(value)

	if percent.Valid {
		p := int(percent.Int32)
		c.RolloutPercent = &p
	}

	if len(constraints) > 0 && string(constraints) != "null" {
		c.Constraints = &model.NumberConstraints{}

		if err := json.Unmarshal(constraints, c.Constraints); err != nil {
			return nil, fmt.Errorf("decode constraints: %w", err)
		}
	}

	return &c, nil
}

func (r *ConfigRepository) Revision(ctx context.Context) (int64, error) {

	var revision int64

	if err := r.db.QueryRowContext(ctx, getRevisionQuery).Scan(&revision); err != nil {
		return 0, fmt.Errorf("get revision: %w", err)
	}

	return revision, nil
}

// Snapshot читает revision, настройки и исключения в одной транзакции REPEATABLE READ
func (r *ConfigRepository) Snapshot(ctx context.Context) (*model.Snapshot, error) {

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})

	if err != nil {
		return nil, fmt.Errorf("snapshot: begin read: %w", err)
	}

	defer tx.Rollback()

	snap := &model.Snapshot{}

	if err := tx.QueryRowContext(ctx, getRevisionQuery).Scan(&snap.Revision); err != nil {
		return nil, fmt.Errorf("snapshot: revision: %w", err)
	}

	byID, err := snapshotConfigs(ctx, tx, snap)

	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, getSnapshotOverridesQuery)

	if err != nil {
		return nil, fmt.Errorf("snapshot: select overrides: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			configID, userID int64
			enabled          bool
		)

		if err := rows.Scan(&configID, &userID, &enabled); err != nil {
			return nil, fmt.Errorf("snapshot: scan override: %w", err)
		}

		i, ok := byID[configID]

		if !ok {
			continue
		}

		if enabled {
			snap.Entries[i].Include = append(snap.Entries[i].Include, userID)
		} else {
			snap.Entries[i].Exclude = append(snap.Entries[i].Exclude, userID)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("snapshot: read overrides: %w", err)
	}

	return snap, nil
}

func snapshotConfigs(ctx context.Context, tx *sql.Tx, snap *model.Snapshot) (map[int64]int, error) {

	rows, err := tx.QueryContext(ctx, getAliveConfigsQuery)

	if err != nil {
		return nil, fmt.Errorf("snapshot: select configs: %w", err)
	}

	defer rows.Close()

	byID := map[int64]int{}

	for rows.Next() {
		c, err := scanConfig(rows)

		if err != nil {
			return nil, fmt.Errorf("snapshot: scan config: %w", err)
		}

		byID[c.ID] = len(snap.Entries)
		snap.Entries = append(snap.Entries, model.SnapshotEntry{
			Scope: c.Scope, Name: c.Name, Kind: c.Kind, ValueType: c.ValueType,
			Value: c.Value, RolloutPercent: c.RolloutPercent, RolloutSalt: c.RolloutSalt,
			ClientVisible: c.ClientVisible, Version: c.Version,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("snapshot: read configs: %w", err)
	}

	return byID, nil
}

func (r *ConfigRepository) ListConfigs(ctx context.Context, filter model.ListFilter) ([]model.Config, error) {

	where := []string{"c.deleted_at IS NULL"}
	var args []any

	if filter.Scope != "" {
		args = append(args, filter.Scope)
		where = append(where, fmt.Sprintf("c.scope = $%d", len(args)))
	}

	if filter.Kind != "" {
		args = append(args, filter.Kind)
		where = append(where, fmt.Sprintf("c.kind = $%d", len(args)))
	}

	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+escapeLike(strings.ToLower(q))+"%")
		where = append(where, fmt.Sprintf(`lower(c.scope || '.' || c.name) LIKE $%d ESCAPE '\'`, len(args)))
	}

	rows, err := r.db.QueryContext(ctx, selectConfigsQuery+" WHERE "+strings.Join(where, " AND ")+" ORDER BY c.scope, c.name", args...)

	if err != nil {
		return nil, fmt.Errorf("list configs: %w", err)
	}

	defer rows.Close()

	items := make([]model.Config, 0)

	for rows.Next() {
		c, err := scanConfig(rows)

		if err != nil {
			return nil, fmt.Errorf("list configs: scan: %w", err)
		}

		items = append(items, *c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list configs: read: %w", err)
	}

	return items, nil
}

func escapeLike(s string) string {

	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *ConfigRepository) GetConfig(ctx context.Context, id int64) (*model.Config, error) {

	c, err := scanConfig(r.db.QueryRowContext(ctx, getConfigQuery, id))

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get config id=%d: %w", id, err)
	}

	return c, nil
}

func (r *ConfigRepository) ListOverrides(ctx context.Context, configID int64) ([]model.Override, error) {

	rows, err := r.db.QueryContext(ctx, getOverridesQuery, configID)

	if err != nil {
		return nil, fmt.Errorf("list overrides config_id=%d: %w", configID, err)
	}

	defer rows.Close()

	items := make([]model.Override, 0)

	for rows.Next() {
		var o model.Override

		if err := rows.Scan(&o.UserID, &o.Email, &o.Enabled, &o.CreatedAt, &o.CreatedBy.UserID, &o.CreatedBy.Email); err != nil {
			return nil, fmt.Errorf("list overrides: scan: %w", err)
		}

		items = append(items, o)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list overrides: read: %w", err)
	}

	return items, nil
}

// configState - поля настройки, которые пишутся в историю
func configState(c *model.Config) map[string]any {

	return map[string]any{
		"value":           json.RawMessage(c.Value),
		"rollout_percent": c.RolloutPercent,
		"constraints":     c.Constraints,
		"client_visible":  c.ClientVisible,
		"description":     c.Description,
	}
}

func diff(before, after map[string]any) (map[string]any, map[string]any) {

	b, a := map[string]any{}, map[string]any{}

	for _, k := range slices.Sorted(maps.Keys(after)) {
		if canonicalJSON(before[k]) != canonicalJSON(after[k]) {
			b[k], a[k] = before[k], after[k]
		}
	}

	return b, a
}

// canonicalJSON - JSON с отсортированными ключами: jsonb возвращает объект в своём порядке
func canonicalJSON(v any) string {

	raw, _ := json.Marshal(v)
	var parsed any

	if err := json.Unmarshal(raw, &parsed); err != nil {
		return string(raw)
	}

	out, _ := json.Marshal(parsed)

	return string(out)
}

func (r *ConfigRepository) CreateConfig(ctx context.Context, actor int64, nc model.NewConfig, salt string) (*model.Config, error) {

	var id int64

	err := r.inAdminTx(ctx, actor, func(tx *sql.Tx) error {

		var saltArg any

		if nc.Kind == model.KindFlag {
			saltArg = salt
		}

		err := tx.QueryRowContext(ctx, insertConfigQuery,
			nc.Scope, nc.Name, nc.Kind, nc.ValueType, string(nc.Value), nc.RolloutPercent, saltArg,
			constraintsArg(nc.Constraints), nc.ClientVisible, nc.Description, actor,
		).Scan(&id)

		if isUniqueViolation(err) {
			return model.ErrAlreadyExists
		}

		if err != nil {
			return fmt.Errorf("insert config: %w", err)
		}

		state := configState(&model.Config{Value: nc.Value, RolloutPercent: nc.RolloutPercent, Constraints: nc.Constraints,
			ClientVisible: nc.ClientVisible, Description: nc.Description})

		return insertHistory(ctx, tx, &id, nc.Scope+"."+nc.Name, model.ActionCreate, nil, state, actor, nil)
	})

	if err != nil {
		return nil, err
	}

	return r.GetConfig(ctx, id)
}

func lockConfig(ctx context.Context, tx *sql.Tx, id int64) (*model.Config, error) {

	c, err := scanConfig(tx.QueryRowContext(ctx, lockConfigQuery, id))

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("lock config id=%d: %w", id, err)
	}

	return c, nil
}

// lockConfigVersion блокирует настройку и сверяет версию
func lockConfigVersion(ctx context.Context, tx *sql.Tx, id int64, expectedVersion int) (*model.Config, error) {

	c, err := lockConfig(ctx, tx, id)

	if err != nil {
		return nil, err
	}

	if c.Version != expectedVersion {
		return nil, model.ErrVersionConflict
	}

	return c, nil
}

// UpdateConfig меняет настройку; action - update или revert
func (r *ConfigRepository) UpdateConfig(ctx context.Context, actor, id int64, upd model.ConfigUpdate, action string, revertedFrom *int64) (*model.Config, error) {

	err := r.inAdminTx(ctx, actor, func(tx *sql.Tx) error {

		current, err := lockConfigVersion(ctx, tx, id, upd.ExpectedVersion)

		if err != nil {
			return err
		}

		next := *current
		next.Value, next.RolloutPercent, next.Constraints = upd.Value, upd.RolloutPercent, upd.Constraints
		next.ClientVisible, next.Description = upd.ClientVisible, upd.Description

		before, after := diff(configState(current), configState(&next))

		if len(after) == 0 {
			return nil
		}

		_, err = tx.ExecContext(ctx, updateConfigQuery,
			id, string(next.Value), next.RolloutPercent, constraintsArg(next.Constraints), next.ClientVisible, next.Description, actor)

		if err != nil {
			return fmt.Errorf("update config id=%d: %w", id, err)
		}

		return insertHistory(ctx, tx, &id, current.Key(), action, before, after, actor, revertedFrom)
	})

	if err != nil {
		return nil, err
	}

	return r.GetConfig(ctx, id)
}

func (r *ConfigRepository) DeleteConfig(ctx context.Context, actor, id int64, expectedVersion int) error {

	return r.inAdminTx(ctx, actor, func(tx *sql.Tx) error {

		current, err := lockConfigVersion(ctx, tx, id, expectedVersion)

		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, deleteConfigQuery, id, actor); err != nil {
			return fmt.Errorf("delete config id=%d: %w", id, err)
		}

		return insertHistory(ctx, tx, &id, current.Key(), model.ActionDelete, configState(current), nil, actor, nil)
	})
}

// SetOverride создаёт или меняет исключение флага и возвращает сохранённую запись
func (r *ConfigRepository) SetOverride(ctx context.Context, actor, configID int64, user model.UserRef, enabled bool) (*model.Override, error) {

	err := r.inAdminTx(ctx, actor, func(tx *sql.Tx) error {

		c, err := lockConfig(ctx, tx, configID)

		if err != nil {
			return err
		}

		if c.Kind != model.KindFlag {
			return model.ErrNotAFlag
		}

		var prev sql.NullBool
		err = tx.QueryRowContext(ctx, getOverrideQuery, configID, user.UserID).Scan(&prev)

		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("get override: %w", err)
		}

		if prev.Valid && prev.Bool == enabled {
			return nil
		}

		if !prev.Valid && c.OverridesCount >= model.MaxOverridesPerFlag {
			return model.ErrTooManyOverride
		}

		if _, err := tx.ExecContext(ctx, upsertOverrideQuery, configID, user.UserID, enabled, actor); err != nil {
			return fmt.Errorf("upsert override: %w", err)
		}

		if err := touchConfig(ctx, tx, configID, actor); err != nil {
			return err
		}

		var before any

		if prev.Valid {
			before = map[string]any{"user_id": user.UserID, "email": user.Email, "enabled": prev.Bool}
		}

		after := map[string]any{"user_id": user.UserID, "email": user.Email, "enabled": enabled}

		return insertHistory(ctx, tx, &configID, c.Key(), model.ActionOverrideSet, before, after, actor, nil)
	})

	if err != nil {
		return nil, err
	}

	var o model.Override
	err = r.db.QueryRowContext(ctx, getOverrideDetailsQuery, configID, user.UserID).
		Scan(&o.UserID, &o.Email, &o.Enabled, &o.CreatedAt, &o.CreatedBy.UserID, &o.CreatedBy.Email)

	if err != nil {
		return nil, fmt.Errorf("get override config_id=%d user_id=%d: %w", configID, user.UserID, err)
	}

	return &o, nil
}

func (r *ConfigRepository) DeleteOverride(ctx context.Context, actor, configID, userID int64) error {

	return r.inAdminTx(ctx, actor, func(tx *sql.Tx) error {

		c, err := lockConfig(ctx, tx, configID)

		if err != nil {
			return err
		}

		var (
			enabled bool
			email   string
		)

		err = tx.QueryRowContext(ctx, deleteOverrideQuery, configID, userID).Scan(&enabled, &email)

		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("delete override: %w", err)
		}

		if err := touchConfig(ctx, tx, configID, actor); err != nil {
			return err
		}

		before := map[string]any{"user_id": userID, "email": email, "enabled": enabled}

		return insertHistory(ctx, tx, &configID, c.Key(), model.ActionOverrideDelete, before, nil, actor, nil)
	})
}

func touchConfig(ctx context.Context, tx *sql.Tx, id, actor int64) error {

	if _, err := tx.ExecContext(ctx, touchConfigQuery, id, actor); err != nil {
		return fmt.Errorf("touch config id=%d: %w", id, err)
	}

	return nil
}

// inAdminTx - транзакция от имени админа: строка в admin держится до коммита,
// поэтому отзыв прав не проскочит между проверкой и записью
func (r *ConfigRepository) inAdminTx(ctx context.Context, actor int64, fn func(tx *sql.Tx) error) error {

	return r.inTx(ctx, func(tx *sql.Tx) error {

		if err := lockAdmin(ctx, tx, actor); err != nil {
			return err
		}

		return fn(tx)
	})
}

func (r *ConfigRepository) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func jsonArg(v any) any {

	if v == nil {
		return nil
	}

	if m, ok := v.(map[string]any); ok && m == nil {
		return nil
	}

	b, err := json.Marshal(v)

	if err != nil || string(b) == "null" {
		return nil
	}

	return string(b)
}

func constraintsArg(c *model.NumberConstraints) any {

	if c == nil {
		return nil
	}

	b, _ := json.Marshal(c)

	return string(b)
}

func isUniqueViolation(err error) bool {

	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}

const configColumns = `
	c.id, c.scope, c.name, c.kind, c.value_type, c.value, c.rollout_percent, COALESCE(c.rollout_salt, ''),
	c.constraints, c.client_visible, c.description, c.version, c.created_at, c.updated_at,
	COALESCE(c.updated_by, 0), COALESCE(u.email, ''),
	(SELECT count(*) FROM onlineconf.flag_override o WHERE o.config_id = c.id)`

const selectConfigsQuery = `
	SELECT ` + configColumns + `
	FROM onlineconf.config c
	LEFT JOIN public."user" u ON u.id = c.updated_by`

const getConfigQuery = selectConfigsQuery + `
	WHERE c.id = $1 AND c.deleted_at IS NULL`

const lockConfigQuery = getConfigQuery + `
	FOR UPDATE OF c`

const getAliveConfigsQuery = selectConfigsQuery + `
	WHERE c.deleted_at IS NULL
	ORDER BY c.id`

const getRevisionQuery = `
	SELECT revision FROM onlineconf.state WHERE id = 1`

const bumpRevisionQuery = `
	UPDATE onlineconf.state SET revision = revision + 1 WHERE id = 1`

const getSnapshotOverridesQuery = `
	SELECT o.config_id, o.user_id, o.enabled
	FROM onlineconf.flag_override o
	JOIN onlineconf.config c ON c.id = o.config_id AND c.deleted_at IS NULL
	ORDER BY o.config_id, o.user_id`

const selectOverridesQuery = `
	SELECT o.user_id, COALESCE(u.email, ''), o.enabled, o.created_at, o.created_by, COALESCE(cb.email, '')
	FROM onlineconf.flag_override o
	LEFT JOIN public."user" u ON u.id = o.user_id
	LEFT JOIN public."user" cb ON cb.id = o.created_by`

const getOverridesQuery = selectOverridesQuery + `
	WHERE o.config_id = $1
	ORDER BY o.created_at DESC, o.user_id`

const getOverrideDetailsQuery = selectOverridesQuery + `
	WHERE o.config_id = $1 AND o.user_id = $2`

const insertConfigQuery = `
	INSERT INTO onlineconf.config
		(scope, name, kind, value_type, value, rollout_percent, rollout_salt, constraints, client_visible, description, updated_by)
	VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8::jsonb, $9, $10, $11)
	RETURNING id`

const updateConfigQuery = `
	UPDATE onlineconf.config
	SET value = $2::jsonb, rollout_percent = $3, constraints = $4::jsonb, client_visible = $5, description = $6,
	    version = version + 1, updated_at = now(), updated_by = $7
	WHERE id = $1`

const deleteConfigQuery = `
	UPDATE onlineconf.config
	SET deleted_at = now(), updated_at = now(), updated_by = $2, version = version + 1
	WHERE id = $1`

const touchConfigQuery = `
	UPDATE onlineconf.config
	SET version = version + 1, updated_at = now(), updated_by = $2
	WHERE id = $1`

const getOverrideQuery = `
	SELECT enabled FROM onlineconf.flag_override WHERE config_id = $1 AND user_id = $2`

const upsertOverrideQuery = `
	INSERT INTO onlineconf.flag_override (config_id, user_id, enabled, created_by)
	VALUES ($1, $2, $3, $4)
	ON CONFLICT (config_id, user_id)
	DO UPDATE SET enabled = EXCLUDED.enabled, created_by = EXCLUDED.created_by, created_at = now()`

const deleteOverrideQuery = `
	DELETE FROM onlineconf.flag_override o
	WHERE o.config_id = $1 AND o.user_id = $2
	RETURNING o.enabled, COALESCE((SELECT email FROM public."user" WHERE id = $2), '')`
