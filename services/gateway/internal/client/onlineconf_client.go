package client

import (
	"context"
	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/model"
	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
)

type OnlineConfAdapter struct {
	client pb.ConfigAdminClient
}

func NewOnlineConfAdapter(client pb.ConfigAdminClient) *OnlineConfAdapter {
	return &OnlineConfAdapter{client: client}
}

func (a *OnlineConfAdapter) IsAdmin(ctx context.Context, userID int64) (bool, error) {
	response, err := a.client.Me(ctx, &pb.MeRequest{ActorId: userID})
	if err != nil {
		return false, err
	}
	return response.GetIsAdmin(), nil
}

func (a *OnlineConfAdapter) Me(ctx context.Context, userID int64) (bool, model.UserRef, error) {
	response, err := a.client.Me(ctx, &pb.MeRequest{ActorId: userID})
	if err != nil {
		return false, model.UserRef{}, err
	}
	return response.GetIsAdmin(), mapper.UserRefFromProto(response.GetUser()), nil
}

func (a *OnlineConfAdapter) ListSettings(ctx context.Context, userID int64, filter model.SettingsFilter) ([]model.Setting, error) {
	response, err := a.client.ListConfigs(ctx, &pb.ListConfigsRequest{ActorId: userID, Scope: filter.Scope, Kind: filter.Kind, Query: filter.Query})
	if err != nil {
		return nil, err
	}

	items := make([]model.Setting, 0, len(response.GetItems()))
	for _, c := range response.GetItems() {
		items = append(items, mapper.SettingFromProto(c))
	}
	return items, nil
}

func (a *OnlineConfAdapter) GetSetting(ctx context.Context, userID, id int64) (*model.SettingDetails, error) {
	response, err := a.client.GetConfig(ctx, &pb.GetConfigRequest{ActorId: userID, Id: id})
	if err != nil {
		return nil, err
	}
	return mapper.SettingDetailsFromProto(response), nil
}

func (a *OnlineConfAdapter) CreateSetting(ctx context.Context, userID int64, setting model.NewSetting) (*model.Setting, error) {
	response, err := a.client.CreateConfig(ctx, &pb.CreateConfigRequest{
		ActorId:        userID,
		Scope:          setting.Scope,
		Name:           setting.Name,
		Kind:           setting.Kind,
		ValueType:      setting.ValueType,
		ValueJson:      setting.Value,
		RolloutPercent: setting.RolloutPercent,
		Constraints:    mapper.ConstraintsToProto(setting.Constraints),
		ClientVisible:  setting.ClientVisible,
		Description:    setting.Description,
	})
	if err != nil {
		return nil, err
	}

	created := mapper.SettingFromProto(response)
	return &created, nil
}

func (a *OnlineConfAdapter) UpdateSetting(ctx context.Context, userID, id int64, update model.SettingUpdate) (*model.Setting, error) {
	response, err := a.client.UpdateConfig(ctx, &pb.UpdateConfigRequest{
		ActorId:         userID,
		Id:              id,
		ValueJson:       update.Value,
		RolloutPercent:  update.RolloutPercent,
		Constraints:     mapper.ConstraintsToProto(update.Constraints),
		ClientVisible:   update.ClientVisible,
		Description:     update.Description,
		ExpectedVersion: update.Version,
	})
	if err != nil {
		return nil, err
	}

	updated := mapper.SettingFromProto(response)
	return &updated, nil
}

func (a *OnlineConfAdapter) DeleteSetting(ctx context.Context, userID, id int64, version int32) error {
	_, err := a.client.DeleteConfig(ctx, &pb.DeleteConfigRequest{ActorId: userID, Id: id, ExpectedVersion: version})
	return err
}

func (a *OnlineConfAdapter) Evaluate(ctx context.Context, userID, id, targetID int64) (*model.SettingEvaluation, error) {
	response, err := a.client.Evaluate(ctx, &pb.EvaluateRequest{ActorId: userID, ConfigId: id, UserId: targetID})
	if err != nil {
		return nil, err
	}
	return mapper.SettingEvaluationFromProto(response), nil
}

func (a *OnlineConfAdapter) SetOverride(ctx context.Context, userID, id, targetID int64, email string, enabled bool) (*model.SettingOverride, error) {
	response, err := a.client.SetOverride(ctx, &pb.SetOverrideRequest{ActorId: userID, ConfigId: id, UserId: targetID, Email: email, Enabled: enabled})
	if err != nil {
		return nil, err
	}

	override := mapper.SettingOverrideFromProto(response)
	return &override, nil
}

func (a *OnlineConfAdapter) DeleteOverride(ctx context.Context, userID, id, targetID int64) error {
	_, err := a.client.DeleteOverride(ctx, &pb.DeleteOverrideRequest{ActorId: userID, ConfigId: id, UserId: targetID})
	return err
}

func (a *OnlineConfAdapter) History(ctx context.Context, userID int64, query model.SettingHistoryQuery) (*model.SettingHistoryPage, error) {
	response, err := a.client.ListHistory(ctx, &pb.ListHistoryRequest{ActorId: userID, ConfigId: query.ConfigID, BeforeId: query.BeforeID, Limit: query.Limit})
	if err != nil {
		return nil, err
	}

	page := &model.SettingHistoryPage{Items: make([]model.SettingHistoryEntry, 0, len(response.GetItems())), NextBeforeID: response.NextBeforeId}
	for _, h := range response.GetItems() {
		page.Items = append(page.Items, mapper.SettingHistoryEntryFromProto(h))
	}
	return page, nil
}

func (a *OnlineConfAdapter) RevertHistory(ctx context.Context, userID, historyID int64, version int32) (*model.Setting, error) {
	response, err := a.client.RevertHistory(ctx, &pb.RevertHistoryRequest{ActorId: userID, HistoryId: historyID, ExpectedVersion: version})
	if err != nil {
		return nil, err
	}

	reverted := mapper.SettingFromProto(response)
	return &reverted, nil
}

func (a *OnlineConfAdapter) ListAdmins(ctx context.Context, userID int64) ([]model.SettingsAdmin, error) {
	response, err := a.client.ListAdmins(ctx, &pb.ListAdminsRequest{ActorId: userID})
	if err != nil {
		return nil, err
	}

	admins := make([]model.SettingsAdmin, 0, len(response.GetItems()))
	for _, admin := range response.GetItems() {
		admins = append(admins, mapper.SettingsAdminFromProto(admin))
	}
	return admins, nil
}

func (a *OnlineConfAdapter) AddAdmin(ctx context.Context, userID int64, email string) (*model.SettingsAdmin, error) {
	response, err := a.client.AddAdmin(ctx, &pb.AddAdminRequest{ActorId: userID, Email: email})
	if err != nil {
		return nil, err
	}

	admin := mapper.SettingsAdminFromProto(response)
	return &admin, nil
}

func (a *OnlineConfAdapter) RemoveAdmin(ctx context.Context, userID, targetID int64) error {
	_, err := a.client.RemoveAdmin(ctx, &pb.RemoveAdminRequest{ActorId: userID, UserId: targetID})
	return err
}
