package grpc

import (
	"time"

	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	"dating-app/services/onlineconf/internal/model"
)

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func userRefToProto(u model.UserRef) *pb.UserRef {

	return &pb.UserRef{UserId: u.UserID, Email: u.Email}
}

func constraintsToProto(c *model.NumberConstraints) *pb.NumberConstraints {

	if c == nil {
		return nil
	}

	return &pb.NumberConstraints{Min: c.Min, Max: c.Max, Integer: c.Integer}
}

func constraintsFromProto(c *pb.NumberConstraints) *model.NumberConstraints {

	if c == nil {
		return nil
	}

	return &model.NumberConstraints{Min: c.Min, Max: c.Max, Integer: c.GetInteger()}
}

func percentToProto(p *int) *int32 {

	if p == nil {
		return nil
	}

	v := int32(*p)
	return &v
}

func percentFromProto(p *int32) *int {

	if p == nil {
		return nil
	}

	v := int(*p)
	return &v
}

func configToProto(c *model.Config) *pb.Config {

	return &pb.Config{
		Id: c.ID, Scope: c.Scope, Name: c.Name, Kind: c.Kind, ValueType: c.ValueType, ValueJson: c.Value,
		RolloutPercent: percentToProto(c.RolloutPercent), Constraints: constraintsToProto(c.Constraints),
		ClientVisible: c.ClientVisible, Description: c.Description, Version: int32(c.Version),
		OverridesCount: int32(c.OverridesCount), CreatedAt: ts(c.CreatedAt), UpdatedAt: ts(c.UpdatedAt),
		UpdatedBy: userRefToProto(c.UpdatedBy),
	}
}

func overrideToProto(o *model.Override) *pb.Override {

	return &pb.Override{UserId: o.UserID, Email: o.Email, Enabled: o.Enabled, CreatedAt: ts(o.CreatedAt), CreatedBy: userRefToProto(o.CreatedBy)}
}

func historyToProto(h *model.HistoryEntry) *pb.HistoryEntry {

	return &pb.HistoryEntry{
		Id: h.ID, ConfigId: h.ConfigID, Key: h.Key, Action: h.Action, BeforeJson: h.Before, AfterJson: h.After,
		Actor: userRefToProto(h.Actor), CreatedAt: ts(h.CreatedAt), RevertedFrom: h.RevertedFrom,
	}
}

func adminToProto(a *model.Admin) *pb.Admin {

	out := &pb.Admin{UserId: a.UserID, Email: a.Email, CreatedAt: ts(a.CreatedAt)}

	if a.GrantedBy != nil {
		out.GrantedBy = userRefToProto(*a.GrantedBy)
	}

	return out
}

func snapshotEntryToProto(e *model.SnapshotEntry) *pb.SnapshotEntry {

	out := &pb.SnapshotEntry{
		Scope: e.Scope, Name: e.Name, Kind: e.Kind, ValueType: e.ValueType, ValueJson: e.Value,
		RolloutSalt: e.RolloutSalt, ClientVisible: e.ClientVisible, Include: e.Include, Exclude: e.Exclude,
		Version: int32(e.Version),
	}

	if e.RolloutPercent != nil {
		out.RolloutPercent = int32(*e.RolloutPercent)
	}

	return out
}
