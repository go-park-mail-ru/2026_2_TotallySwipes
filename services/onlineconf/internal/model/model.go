package model

import (
	"dating-app/pkg/onlineconf"
	"encoding/json"
	"time"
)

var Scopes = []string{"frontend", "gateway", "auth", "profile", "matching", "chat"}

const (
	KindFlag   = "flag"
	KindConfig = "config"

	MaxOverridesPerFlag = 10000
	MaxValueBytes       = 64 << 10
	MaxStringRunes      = 4096
	MaxDescriptionRunes = 1000
	MaxQueryRunes       = 100

	HistoryDefaultLimit = 50
	HistoryMaxLimit     = 100
)

const (
	ActionCreate         = "create"
	ActionUpdate         = "update"
	ActionDelete         = "delete"
	ActionRevert         = "revert"
	ActionOverrideSet    = "override_set"
	ActionOverrideDelete = "override_delete"
	ActionAdminAdd       = "admin_add"
	ActionAdminRemove    = "admin_remove"
)

const (
	ValueTypeBool   = "bool"
	ValueTypeNumber = "number"
	ValueTypeString = "string"
	ValueTypeArray  = "array"
	ValueTypeJSON   = "json"
)

var ValueTypes = []string{ValueTypeBool, ValueTypeNumber, ValueTypeString, ValueTypeArray, ValueTypeJSON}

type UserRef struct {
	UserID int64
	Email  string
}

type NumberConstraints struct {
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Integer bool     `json:"integer,omitempty"`
}

type Config struct {
	ID             int64
	Scope          string
	Name           string
	Kind           string
	ValueType      string
	Value          json.RawMessage
	RolloutPercent *int
	RolloutSalt    string
	Constraints    *NumberConstraints
	ClientVisible  bool
	Description    string
	Version        int
	OverridesCount int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	UpdatedBy      UserRef
}

func (c *Config) Key() string {

	return c.Scope + "." + c.Name
}

type Override struct {
	UserID    int64
	Email     string
	Enabled   bool
	CreatedAt time.Time
	CreatedBy UserRef
}

type HistoryEntry struct {
	ID           int64
	ConfigID     *int64
	Key          string
	Action       string
	Before       json.RawMessage
	After        json.RawMessage
	Actor        UserRef
	CreatedAt    time.Time
	RevertedFrom *int64
}

type Admin struct {
	UserID    int64
	Email     string
	GrantedBy *UserRef
	CreatedAt time.Time
}

type SnapshotEntry struct {
	Scope          string
	Name           string
	Kind           string
	ValueType      string
	Value          json.RawMessage
	RolloutPercent *int
	RolloutSalt    string
	ClientVisible  bool
	Version        int
	Include        []int64
	Exclude        []int64
}

type Snapshot struct {
	Revision int64
	Entries  []SnapshotEntry
}

type NewConfig struct {
	Scope          string
	Name           string
	Kind           string
	ValueType      string
	Value          json.RawMessage
	RolloutPercent *int
	Constraints    *NumberConstraints
	ClientVisible  bool
	Description    string
}

type ConfigUpdate struct {
	Value           json.RawMessage
	RolloutPercent  *int
	Constraints     *NumberConstraints
	ClientVisible   bool
	Description     string
	ExpectedVersion int
}

// SourceSavedConfiguration - проверка флага идёт по сохранённой версии
const SourceSavedConfiguration = "saved_configuration"

type ListFilter struct {
	Scope string
	Kind  string
	Query string
}

// EvaluateResult - результат проверки флага для пользователя по сохранённой версии
type EvaluateResult struct {
	UserID         int64
	Result         onlineconf.Result
	FlagVersion    int
	ConfigRevision int64
	EvaluatedAt    time.Time
}
