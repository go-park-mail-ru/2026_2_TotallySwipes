package mapper

import (
	"dating-app/services/gateway/internal/model"
	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	"encoding/json"
)

func UserRefFromProto(u *pb.UserRef) model.UserRef {
	return model.UserRef{UserID: u.GetUserId(), Email: u.GetEmail()}
}

func rawOrNull(b []byte) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(b)
}

func ConstraintsFromProto(c *pb.NumberConstraints) *model.NumberConstraints {
	if c == nil {
		return nil
	}
	return &model.NumberConstraints{Min: c.Min, Max: c.Max, Integer: c.GetInteger()}
}

func ConstraintsToProto(c *model.NumberConstraints) *pb.NumberConstraints {
	if c == nil {
		return nil
	}
	return &pb.NumberConstraints{Min: c.Min, Max: c.Max, Integer: c.Integer}
}

func SettingFromProto(c *pb.Config) model.Setting {
	return model.Setting{
		ID:             c.GetId(),
		Scope:          c.GetScope(),
		Name:           c.GetName(),
		Kind:           c.GetKind(),
		ValueType:      c.GetValueType(),
		Value:          rawOrNull(c.GetValueJson()),
		RolloutPercent: c.RolloutPercent,
		Constraints:    ConstraintsFromProto(c.GetConstraints()),
		ClientVisible:  c.GetClientVisible(),
		Description:    c.GetDescription(),
		Version:        c.GetVersion(),
		OverridesCount: c.GetOverridesCount(),
		CreatedAt:      c.GetCreatedAt(),
		UpdatedAt:      c.GetUpdatedAt(),
		UpdatedBy:      UserRefFromProto(c.GetUpdatedBy()),
	}
}

func SettingOverrideFromProto(o *pb.Override) model.SettingOverride {
	return model.SettingOverride{
		UserID:    o.GetUserId(),
		Email:     o.GetEmail(),
		Enabled:   o.GetEnabled(),
		CreatedAt: o.GetCreatedAt(),
		CreatedBy: UserRefFromProto(o.GetCreatedBy()),
	}
}

func SettingDetailsFromProto(d *pb.ConfigDetails) *model.SettingDetails {
	details := &model.SettingDetails{Setting: SettingFromProto(d.GetConfig()), Overrides: make([]model.SettingOverride, 0, len(d.GetOverrides()))}
	for _, o := range d.GetOverrides() {
		details.Overrides = append(details.Overrides, SettingOverrideFromProto(o))
	}
	return details
}

func SettingEvaluationFromProto(e *pb.EvaluateResponse) *model.SettingEvaluation {
	return &model.SettingEvaluation{
		UserID:         e.GetUserId(),
		Enabled:        e.GetEnabled(),
		Reason:         e.GetReason(),
		FlagVersion:    e.GetFlagVersion(),
		ConfigRevision: e.GetConfigRevision(),
		Bucket:         e.Bucket,
		Threshold:      e.Threshold,
		EvaluatedAt:    e.GetEvaluatedAt(),
		Source:         e.GetSource(),
	}
}

func SettingHistoryEntryFromProto(h *pb.HistoryEntry) model.SettingHistoryEntry {
	return model.SettingHistoryEntry{
		ID:           h.GetId(),
		ConfigID:     h.ConfigId,
		Key:          h.GetKey(),
		Action:       h.GetAction(),
		Before:       rawOrNull(h.GetBeforeJson()),
		After:        rawOrNull(h.GetAfterJson()),
		Actor:        UserRefFromProto(h.GetActor()),
		CreatedAt:    h.GetCreatedAt(),
		RevertedFrom: h.RevertedFrom,
	}
}

func SettingsAdminFromProto(a *pb.Admin) model.SettingsAdmin {
	admin := model.SettingsAdmin{UserID: a.GetUserId(), Email: a.GetEmail(), CreatedAt: a.GetCreatedAt()}
	if a.GetGrantedBy() != nil {
		grantedBy := UserRefFromProto(a.GetGrantedBy())
		admin.GrantedBy = &grantedBy
	}
	return admin
}
