package model

import (
	"encoding/json"
)

type UserRef struct {
	UserID int64
	Email  string
}

type NumberConstraints struct {
	Min     *float64
	Max     *float64
	Integer bool
}

// Setting - конфиг или флаг OnlineConf
type Setting struct {
	ID             int64
	Scope          string
	Name           string
	Kind           string
	ValueType      string
	Value          json.RawMessage
	RolloutPercent *int32
	Constraints    *NumberConstraints
	ClientVisible  bool
	Description    string
	Version        int32
	OverridesCount int32
	CreatedAt      string
	UpdatedAt      string
	UpdatedBy      UserRef
}

type SettingOverride struct {
	UserID    int64
	Email     string
	Enabled   bool
	CreatedAt string
	CreatedBy UserRef
}

type SettingDetails struct {
	Setting
	Overrides []SettingOverride
}

type SettingsFilter struct {
	Scope string
	Kind  string
	Query string
}

type NewSetting struct {
	Scope          string
	Name           string
	Kind           string
	ValueType      string
	Value          json.RawMessage
	RolloutPercent *int32
	Constraints    *NumberConstraints
	ClientVisible  bool
	Description    string
}

type SettingUpdate struct {
	Value          json.RawMessage
	RolloutPercent *int32
	Constraints    *NumberConstraints
	ClientVisible  bool
	Description    string
	Version        int32
}

type SettingEvaluation struct {
	UserID         int64
	Enabled        bool
	Reason         string
	FlagVersion    int32
	ConfigRevision int64
	Bucket         *int32
	Threshold      *int32
	EvaluatedAt    string
	Source         string
}

type SettingHistoryEntry struct {
	ID           int64
	ConfigID     *int64
	Key          string
	Action       string
	Before       json.RawMessage
	After        json.RawMessage
	Actor        UserRef
	CreatedAt    string
	RevertedFrom *int64
}

type SettingHistoryPage struct {
	Items        []SettingHistoryEntry
	NextBeforeID *int64
}

type SettingHistoryQuery struct {
	ConfigID *int64
	BeforeID *int64
	Limit    int32
}

type SettingsAdmin struct {
	UserID    int64
	Email     string
	GrantedBy *UserRef
	CreatedAt string
}

// ClientSettings - client_visible настройки для пользователя, флаги уже вычислены
type ClientSettings struct {
	Revision int64
	Flags    map[string]bool
	Config   map[string]json.RawMessage
}

// PhotoPolicy - profile.photo_upload_policy
type PhotoPolicy struct {
	MaxFileSizeMB    int64    `json:"max_file_size_mb"`
	AllowedMimeTypes []string `json:"allowed_mime_types"`
}
