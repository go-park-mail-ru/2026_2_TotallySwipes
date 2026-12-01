package grpc

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	"dating-app/services/onlineconf/internal/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ConfigService interface {
	Snapshot(ctx context.Context, keys []string, clientVisibleOnly bool) (*model.Snapshot, error)
	Me(ctx context.Context, actor int64) (bool, model.UserRef, error)
	ListConfigs(ctx context.Context, actor int64, filter model.ListFilter) ([]model.Config, error)
	GetConfig(ctx context.Context, actor, id int64) (*model.Config, []model.Override, error)
	CreateConfig(ctx context.Context, actor int64, nc model.NewConfig) (*model.Config, error)
	UpdateConfig(ctx context.Context, actor, id int64, upd model.ConfigUpdate) (*model.Config, error)
	DeleteConfig(ctx context.Context, actor, id int64, expectedVersion int) error
	SetOverride(ctx context.Context, actor, configID, userID int64, email string, enabled bool) (*model.Override, error)
	DeleteOverride(ctx context.Context, actor, configID, userID int64) error
	Evaluate(ctx context.Context, actor, configID, userID int64) (*model.EvaluateResult, error)
	ListHistory(ctx context.Context, actor int64, configID, beforeID *int64, limit int) ([]model.HistoryEntry, *int64, error)
	RevertHistory(ctx context.Context, actor, historyID int64, expectedVersion int) (*model.Config, error)
	ListAdmins(ctx context.Context, actor int64) ([]model.Admin, error)
	AddAdmin(ctx context.Context, actor int64, email string) (*model.Admin, error)
	RemoveAdmin(ctx context.Context, actor, userID int64) error
}

// ConfigHandler реализует ConfigReader и ConfigAdmin
type ConfigHandler struct {
	pb.UnimplementedConfigReaderServer
	pb.UnimplementedConfigAdminServer
	configs ConfigService
}

var (
	_ pb.ConfigReaderServer = (*ConfigHandler)(nil)
	_ pb.ConfigAdminServer  = (*ConfigHandler)(nil)
)

func NewConfigHandler(configs ConfigService) *ConfigHandler {

	return &ConfigHandler{configs: configs}
}

func missingRequest() error {

	return status.Error(codes.InvalidArgument, "missing request")
}

func (h *ConfigHandler) GetSnapshot(ctx context.Context, request *pb.GetSnapshotRequest) (*pb.GetSnapshotResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	keys := request.GetKeys()
	visible := request.GetClientVisibleOnly()
	if len(keys) > 100 || (len(keys) > 0 && visible) {
		return nil, status.Error(codes.InvalidArgument, "invalid snapshot filter")
	}

	snap, err := h.configs.Snapshot(ctx, keys, visible)

	if err != nil {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		slog.ErrorContext(ctx, "load onlineconf snapshot", "error", err)
		return nil, status.Error(codes.Unavailable, "settings unavailable")
	}

	if snap.Revision == request.GetKnownRevision() {
		return &pb.GetSnapshotResponse{NotModified: true, Revision: snap.Revision}, nil
	}

	out := &pb.GetSnapshotResponse{Revision: snap.Revision, Entries: make([]*pb.SnapshotEntry, 0, len(snap.Entries))}

	for i := range snap.Entries {
		out.Entries = append(out.Entries, snapshotEntryToProto(&snap.Entries[i]))
	}

	return out, nil
}

func (h *ConfigHandler) Me(ctx context.Context, request *pb.MeRequest) (*pb.MeResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	isAdmin, user, err := h.configs.Me(ctx, request.GetActorId())

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return &pb.MeResponse{IsAdmin: isAdmin, User: userRefToProto(user)}, nil
}

func (h *ConfigHandler) ListConfigs(ctx context.Context, request *pb.ListConfigsRequest) (*pb.ListConfigsResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	items, err := h.configs.ListConfigs(ctx, request.GetActorId(), model.ListFilter{Scope: request.GetScope(), Kind: request.GetKind(), Query: request.GetQuery()})

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	out := &pb.ListConfigsResponse{Items: make([]*pb.Config, 0, len(items))}

	for i := range items {
		out.Items = append(out.Items, configToProto(&items[i]))
	}

	return out, nil
}

func (h *ConfigHandler) GetConfig(ctx context.Context, request *pb.GetConfigRequest) (*pb.ConfigDetails, error) {

	if request == nil {
		return nil, missingRequest()
	}

	c, overrides, err := h.configs.GetConfig(ctx, request.GetActorId(), request.GetId())

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	out := &pb.ConfigDetails{Config: configToProto(c), Overrides: make([]*pb.Override, 0, len(overrides))}

	for i := range overrides {
		out.Overrides = append(out.Overrides, overrideToProto(&overrides[i]))
	}

	return out, nil
}

func (h *ConfigHandler) CreateConfig(ctx context.Context, request *pb.CreateConfigRequest) (*pb.Config, error) {

	if request == nil {
		return nil, missingRequest()
	}

	c, err := h.configs.CreateConfig(ctx, request.GetActorId(), model.NewConfig{
		Scope: request.GetScope(), Name: request.GetName(), Kind: request.GetKind(), ValueType: request.GetValueType(),
		Value: json.RawMessage(request.GetValueJson()), RolloutPercent: percentFromProto(request.RolloutPercent),
		Constraints: constraintsFromProto(request.GetConstraints()), ClientVisible: request.GetClientVisible(),
		Description: strings.TrimSpace(request.GetDescription()),
	})

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return configToProto(c), nil
}

func (h *ConfigHandler) UpdateConfig(ctx context.Context, request *pb.UpdateConfigRequest) (*pb.Config, error) {

	if request == nil {
		return nil, missingRequest()
	}

	c, err := h.configs.UpdateConfig(ctx, request.GetActorId(), request.GetId(), model.ConfigUpdate{
		Value: json.RawMessage(request.GetValueJson()), RolloutPercent: percentFromProto(request.RolloutPercent),
		Constraints: constraintsFromProto(request.GetConstraints()), ClientVisible: request.GetClientVisible(),
		Description: strings.TrimSpace(request.GetDescription()), ExpectedVersion: int(request.GetExpectedVersion()),
	})

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return configToProto(c), nil
}

func (h *ConfigHandler) DeleteConfig(ctx context.Context, request *pb.DeleteConfigRequest) (*pb.Empty, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if err := h.configs.DeleteConfig(ctx, request.GetActorId(), request.GetId(), int(request.GetExpectedVersion())); err != nil {
		return nil, toStatus(ctx, err)
	}

	return &pb.Empty{}, nil
}

func (h *ConfigHandler) SetOverride(ctx context.Context, request *pb.SetOverrideRequest) (*pb.Override, error) {

	if request == nil {
		return nil, missingRequest()
	}

	o, err := h.configs.SetOverride(ctx, request.GetActorId(), request.GetConfigId(), request.GetUserId(), strings.TrimSpace(request.GetEmail()), request.GetEnabled())

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return overrideToProto(o), nil
}

func (h *ConfigHandler) DeleteOverride(ctx context.Context, request *pb.DeleteOverrideRequest) (*pb.Empty, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if err := h.configs.DeleteOverride(ctx, request.GetActorId(), request.GetConfigId(), request.GetUserId()); err != nil {
		return nil, toStatus(ctx, err)
	}

	return &pb.Empty{}, nil
}

func (h *ConfigHandler) Evaluate(ctx context.Context, request *pb.EvaluateRequest) (*pb.EvaluateResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	res, err := h.configs.Evaluate(ctx, request.GetActorId(), request.GetConfigId(), request.GetUserId())

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	out := &pb.EvaluateResponse{
		UserId: res.UserID, Enabled: res.Result.Enabled, Reason: res.Result.Reason,
		FlagVersion: int32(res.FlagVersion), ConfigRevision: res.ConfigRevision,
		EvaluatedAt: ts(res.EvaluatedAt), Source: model.SourceSavedConfiguration,
	}

	if res.Result.Bucket != nil {
		b, t := int32(*res.Result.Bucket), int32(*res.Result.Threshold)
		out.Bucket, out.Threshold = &b, &t
	}

	return out, nil
}

func (h *ConfigHandler) ListHistory(ctx context.Context, request *pb.ListHistoryRequest) (*pb.ListHistoryResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	items, next, err := h.configs.ListHistory(ctx, request.GetActorId(), request.ConfigId, request.BeforeId, int(request.GetLimit()))

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	out := &pb.ListHistoryResponse{Items: make([]*pb.HistoryEntry, 0, len(items)), NextBeforeId: next}

	for i := range items {
		out.Items = append(out.Items, historyToProto(&items[i]))
	}

	return out, nil
}

func (h *ConfigHandler) RevertHistory(ctx context.Context, request *pb.RevertHistoryRequest) (*pb.Config, error) {

	if request == nil {
		return nil, missingRequest()
	}

	c, err := h.configs.RevertHistory(ctx, request.GetActorId(), request.GetHistoryId(), int(request.GetExpectedVersion()))

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return configToProto(c), nil
}

func (h *ConfigHandler) ListAdmins(ctx context.Context, request *pb.ListAdminsRequest) (*pb.ListAdminsResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	items, err := h.configs.ListAdmins(ctx, request.GetActorId())

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	out := &pb.ListAdminsResponse{Items: make([]*pb.Admin, 0, len(items))}

	for i := range items {
		out.Items = append(out.Items, adminToProto(&items[i]))
	}

	return out, nil
}

func (h *ConfigHandler) AddAdmin(ctx context.Context, request *pb.AddAdminRequest) (*pb.Admin, error) {

	if request == nil {
		return nil, missingRequest()
	}

	a, err := h.configs.AddAdmin(ctx, request.GetActorId(), strings.TrimSpace(request.GetEmail()))

	if err != nil {
		return nil, toStatus(ctx, err)
	}

	return adminToProto(a), nil
}

func (h *ConfigHandler) RemoveAdmin(ctx context.Context, request *pb.RemoveAdminRequest) (*pb.Empty, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if err := h.configs.RemoveAdmin(ctx, request.GetActorId(), request.GetUserId()); err != nil {
		return nil, toStatus(ctx, err)
	}

	return &pb.Empty{}, nil
}
