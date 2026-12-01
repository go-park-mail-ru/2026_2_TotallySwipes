package onlineconf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
)

type Entry struct {
	Scope         string
	Name          string
	Kind          string // flag | config
	ValueType     string // bool | number | string | array | json
	Value         json.RawMessage
	ClientVisible bool
	Version       int
	Flag          Flag // заполнен только для kind = flag
}

func (e *Entry) Key() string { return e.Scope + "." + e.Name }

type Snapshot struct {
	Revision int64
	Entries  map[string]*Entry
}

// SnapshotFromProto собирает снимок; ошибка в любой записи отклоняет весь снимок
func SnapshotFromProto(resp *onlineconfpb.GetSnapshotResponse) (*Snapshot, error) {
	if resp.GetRevision() <= 0 {
		return nil, fmt.Errorf("invalid revision %d", resp.GetRevision())
	}

	snap := &Snapshot{Revision: resp.GetRevision(), Entries: make(map[string]*Entry, len(resp.GetEntries()))}
	for _, pe := range resp.GetEntries() {
		e, err := entryFromProto(pe)
		if err != nil {
			return nil, fmt.Errorf("entry %s.%s: %w", pe.GetScope(), pe.GetName(), err)
		}
		if _, dup := snap.Entries[e.Key()]; dup {
			return nil, fmt.Errorf("duplicate key %s", e.Key())
		}
		snap.Entries[e.Key()] = e
	}
	return snap, nil
}

func entryFromProto(pe *onlineconfpb.SnapshotEntry) (*Entry, error) {
	e := &Entry{
		Scope:         pe.GetScope(),
		Name:          pe.GetName(),
		Kind:          pe.GetKind(),
		ValueType:     pe.GetValueType(),
		Value:         json.RawMessage(bytes.Clone(pe.GetValueJson())),
		ClientVisible: pe.GetClientVisible(),
		Version:       int(pe.GetVersion()),
	}
	if e.Scope == "" || e.Name == "" {
		return nil, fmt.Errorf("empty scope or name")
	}
	if err := CheckValueType(e.ValueType, e.Value); err != nil {
		return nil, err
	}

	switch e.Kind {
	case "config":
	case "flag":
		if e.ValueType != "bool" {
			return nil, fmt.Errorf("flag must be bool")
		}
		var enabled bool
		_ = json.Unmarshal(e.Value, &enabled)
		percent := int(pe.GetRolloutPercent())
		if percent < 0 || percent > 100 {
			return nil, fmt.Errorf("rollout percent %d out of range", percent)
		}
		if pe.GetRolloutSalt() == "" {
			return nil, fmt.Errorf("empty rollout salt")
		}
		include := slices.Clone(pe.GetInclude())
		exclude := slices.Clone(pe.GetExclude())
		slices.Sort(include)
		slices.Sort(exclude)
		e.Flag = Flag{
			Scope: e.Scope, Name: e.Name, Enabled: enabled, RolloutPercent: percent,
			RolloutSalt: pe.GetRolloutSalt(), Include: include, Exclude: exclude,
		}
	default:
		return nil, fmt.Errorf("unknown kind %q", e.Kind)
	}
	return e, nil
}

// CheckValueType проверяет, что значение соответствует типу настройки
func CheckValueType(valueType string, raw json.RawMessage) error {
	if !json.Valid(raw) {
		return fmt.Errorf("value is not valid JSON")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("value is not valid JSON")
	}
	switch valueType {
	case "bool":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("значение должно быть true или false")
		}
	case "number":
		n, ok := v.(float64)
		if !ok || math.IsInf(n, 0) || math.IsNaN(n) {
			return fmt.Errorf("значение должно быть числом")
		}
	case "string":
		if _, ok := v.(string); !ok {
			return fmt.Errorf("значение должно быть строкой")
		}
	case "array":
		if _, ok := v.([]any); !ok {
			return fmt.Errorf("значение должно быть JSON-массивом")
		}
	case "json":
		if _, ok := v.(map[string]any); !ok {
			return fmt.Errorf("значение должно быть JSON-объектом")
		}
	default:
		return fmt.Errorf("unknown value type %q", valueType)
	}
	return nil
}
