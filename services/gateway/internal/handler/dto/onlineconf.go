package dto

import (
	"dating-app/services/gateway/internal/model"
	"encoding/json"
	"strconv"
)

// DTO OnlineConf, см. docs/swagger/onlineconf.yaml

//easyjson:json
type OCUserRef struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
}

//easyjson:json
type OCNumberConstraints struct {
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Integer bool     `json:"integer,omitempty"`
}

//easyjson:json
type OCConfig struct {
	ID              int64                `json:"id"`
	Scope           string               `json:"scope"`
	Name            string               `json:"name"`
	Key             string               `json:"key"`
	Kind            string               `json:"kind"`
	ValueType       string               `json:"value_type"`
	Value           json.RawMessage      `json:"value"`
	RolloutPercent  *int32               `json:"rollout_percent"`
	Constraints     *OCNumberConstraints `json:"constraints"`
	RolloutPolicyID *int64               `json:"rollout_policy_id"`
	Rollout         *struct{}            `json:"rollout"`
	ClientVisible   bool                 `json:"client_visible"`
	Description     string               `json:"description"`
	Version         int32                `json:"version"`
	OverridesCount  int32                `json:"overrides_count"`
	CreatedAt       string               `json:"created_at"`
	UpdatedAt       string               `json:"updated_at"`
	UpdatedBy       OCUserRef            `json:"updated_by"`
}

//easyjson:json
type OCOverride struct {
	UserID    int64     `json:"user_id"`
	Email     string    `json:"email"`
	Enabled   bool      `json:"enabled"`
	CreatedAt string    `json:"created_at"`
	CreatedBy OCUserRef `json:"created_by"`
}

//easyjson:json
type OCConfigDetails struct {
	OCConfig
	Overrides []OCOverride `json:"overrides"`
}

//easyjson:skip
type OCConfigCreateRequest struct {
	Scope           string               `json:"scope"`
	Name            string               `json:"name"`
	Kind            string               `json:"kind"`
	ValueType       string               `json:"value_type"`
	Value           json.RawMessage      `json:"value"`
	RolloutPercent  *int32               `json:"rollout_percent"`
	Constraints     *OCNumberConstraints `json:"constraints"`
	RolloutPolicyID *int64               `json:"rollout_policy_id"`
	ClientVisible   bool                 `json:"client_visible"`
	Description     string               `json:"description"`
}

// OCConfigUpdateRequest - PUT заменяет настройку целиком, поэтому client_visible и description обязательны
//
//easyjson:skip
type OCConfigUpdateRequest struct {
	Value           json.RawMessage      `json:"value"`
	RolloutPercent  *int32               `json:"rollout_percent"`
	Constraints     *OCNumberConstraints `json:"constraints"`
	RolloutPolicyID *int64               `json:"rollout_policy_id"`
	ClientVisible   *bool                `json:"client_visible"`
	Description     *string              `json:"description"`
	Version         int32                `json:"version"`
}

// MissingFields - обязательные поля, которых нет в запросе
func (r OCConfigUpdateRequest) MissingFields() map[string]string {
	missing := map[string]string{}
	if len(r.Value) == 0 {
		missing["value"] = "обязательное поле"
	}
	if r.ClientVisible == nil {
		missing["client_visible"] = "обязательное поле"
	}
	if r.Description == nil {
		missing["description"] = "обязательное поле"
	}
	if r.Version <= 0 {
		missing["version"] = "нужна текущая версия настройки"
	}
	return missing
}

//easyjson:json
type OCOverrideRequest struct {
	UserID  int64  `json:"user_id"`
	Email   string `json:"email"`
	Enabled *bool  `json:"enabled"`
}

//easyjson:json
type OCVersionRequest struct {
	Version int32 `json:"version"`
}

//easyjson:json
type OCAdminRequest struct {
	Email string `json:"email"`
}

//easyjson:json
type OCEvaluateResult struct {
	UserID         string `json:"user_id"`
	Enabled        bool   `json:"enabled"`
	Reason         string `json:"reason"`
	FlagVersion    int32  `json:"flag_version"`
	ConfigRevision int64  `json:"config_revision"`
	Bucket         *int32 `json:"bucket"`
	Threshold      *int32 `json:"threshold"`
	EvaluatedAt    string `json:"evaluated_at"`
	Source         string `json:"source"`
}

//easyjson:json
type OCHistoryEntry struct {
	ID           int64           `json:"id"`
	ConfigID     *int64          `json:"config_id"`
	Key          *string         `json:"key"`
	Action       string          `json:"action"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
	Actor        OCUserRef       `json:"actor"`
	CreatedAt    string          `json:"created_at"`
	RevertedFrom *int64          `json:"reverted_from"`
}

//easyjson:json
type OCHistoryPage struct {
	Items        []OCHistoryEntry `json:"items"`
	NextBeforeID *int64           `json:"next_before_id"`
}

//easyjson:json
type OCAdmin struct {
	UserID    int64      `json:"user_id"`
	Email     string     `json:"email"`
	GrantedBy *OCUserRef `json:"granted_by"`
	CreatedAt string     `json:"created_at"`
}

//easyjson:json
type OCScope struct {
	Scope string `json:"scope"`
	Title string `json:"title"`
}

//easyjson:json
type OCConfigsResponse struct {
	Items []OCConfig `json:"items"`
}

//easyjson:json
type OCAdminsResponse struct {
	Items []OCAdmin `json:"items"`
}

//easyjson:json
type OCScopesResponse struct {
	Items []OCScope `json:"items"`
}

//easyjson:json
type OCClientConfig struct {
	Revision int64                      `json:"revision"`
	Flags    map[string]bool            `json:"flags"`
	Config   map[string]json.RawMessage `json:"config"`
}

func userRef(u model.UserRef) OCUserRef {
	return OCUserRef{UserID: u.UserID, Email: u.Email}
}

func constraintsFromModel(c *model.NumberConstraints) *OCNumberConstraints {
	if c == nil {
		return nil
	}
	return &OCNumberConstraints{Min: c.Min, Max: c.Max, Integer: c.Integer}
}

func (c *OCNumberConstraints) toModel() *model.NumberConstraints {
	if c == nil {
		return nil
	}
	return &model.NumberConstraints{Min: c.Min, Max: c.Max, Integer: c.Integer}
}

func NewOCConfig(c model.Setting) OCConfig {
	return OCConfig{
		ID:             c.ID,
		Scope:          c.Scope,
		Name:           c.Name,
		Key:            c.Scope + "." + c.Name,
		Kind:           c.Kind,
		ValueType:      c.ValueType,
		Value:          c.Value,
		RolloutPercent: c.RolloutPercent,
		Constraints:    constraintsFromModel(c.Constraints),
		ClientVisible:  c.ClientVisible,
		Description:    c.Description,
		Version:        c.Version,
		OverridesCount: c.OverridesCount,
		CreatedAt:      c.CreatedAt,
		UpdatedAt:      c.UpdatedAt,
		UpdatedBy:      userRef(c.UpdatedBy),
	}
}

func NewOCConfigs(items []model.Setting) OCConfigsResponse {
	out := OCConfigsResponse{Items: make([]OCConfig, 0, len(items))}
	for _, c := range items {
		out.Items = append(out.Items, NewOCConfig(c))
	}
	return out
}

func NewOCOverride(o model.SettingOverride) OCOverride {
	return OCOverride{UserID: o.UserID, Email: o.Email, Enabled: o.Enabled, CreatedAt: o.CreatedAt, CreatedBy: userRef(o.CreatedBy)}
}

func NewOCConfigDetails(d *model.SettingDetails) OCConfigDetails {
	out := OCConfigDetails{OCConfig: NewOCConfig(d.Setting), Overrides: make([]OCOverride, 0, len(d.Overrides))}
	for _, o := range d.Overrides {
		out.Overrides = append(out.Overrides, NewOCOverride(o))
	}
	return out
}

func NewOCEvaluateResult(e *model.SettingEvaluation) OCEvaluateResult {
	return OCEvaluateResult{
		UserID:         strconv.FormatInt(e.UserID, 10),
		Enabled:        e.Enabled,
		Reason:         e.Reason,
		FlagVersion:    e.FlagVersion,
		ConfigRevision: e.ConfigRevision,
		Bucket:         e.Bucket,
		Threshold:      e.Threshold,
		EvaluatedAt:    e.EvaluatedAt,
		Source:         e.Source,
	}
}

func NewOCHistoryPage(page *model.SettingHistoryPage) OCHistoryPage {
	out := OCHistoryPage{Items: make([]OCHistoryEntry, 0, len(page.Items)), NextBeforeID: page.NextBeforeID}
	for _, h := range page.Items {
		entry := OCHistoryEntry{
			ID:           h.ID,
			ConfigID:     h.ConfigID,
			Action:       h.Action,
			Before:       h.Before,
			After:        h.After,
			Actor:        userRef(h.Actor),
			CreatedAt:    h.CreatedAt,
			RevertedFrom: h.RevertedFrom,
		}
		if h.Key != "" {
			key := h.Key
			entry.Key = &key
		}
		out.Items = append(out.Items, entry)
	}
	return out
}

func NewOCAdmin(a model.SettingsAdmin) OCAdmin {
	out := OCAdmin{UserID: a.UserID, Email: a.Email, CreatedAt: a.CreatedAt}
	if a.GrantedBy != nil {
		grantedBy := userRef(*a.GrantedBy)
		out.GrantedBy = &grantedBy
	}
	return out
}

func NewOCAdmins(items []model.SettingsAdmin) OCAdminsResponse {
	out := OCAdminsResponse{Items: make([]OCAdmin, 0, len(items))}
	for _, a := range items {
		out.Items = append(out.Items, NewOCAdmin(a))
	}
	return out
}

func NewOCClientConfig(s model.ClientSettings) OCClientConfig {
	return OCClientConfig{Revision: s.Revision, Flags: s.Flags, Config: s.Config}
}

func (r OCConfigCreateRequest) ToModel() model.NewSetting {
	return model.NewSetting{
		Scope:          r.Scope,
		Name:           r.Name,
		Kind:           r.Kind,
		ValueType:      r.ValueType,
		Value:          r.Value,
		RolloutPercent: r.RolloutPercent,
		Constraints:    r.Constraints.toModel(),
		ClientVisible:  r.ClientVisible,
		Description:    r.Description,
	}
}

func (r OCConfigUpdateRequest) ToModel() model.SettingUpdate {
	upd := model.SettingUpdate{
		Value:          r.Value,
		RolloutPercent: r.RolloutPercent,
		Constraints:    r.Constraints.toModel(),
		Version:        r.Version,
	}
	if r.ClientVisible != nil {
		upd.ClientVisible = *r.ClientVisible
	}
	if r.Description != nil {
		upd.Description = *r.Description
	}
	return upd
}
