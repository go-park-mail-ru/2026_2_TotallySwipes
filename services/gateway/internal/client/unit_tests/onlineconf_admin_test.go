package client_test

import (
	"context"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/model"
	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	"encoding/json"
	"errors"
	"go.uber.org/mock/gomock"
	"testing"
)

func TestOnlineConfListSettings(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().ListConfigs(ctx, &pb.ListConfigsRequest{ActorId: 5, Scope: "matching", Kind: "flag", Query: "test"}).Return(&pb.ListConfigsResponse{Items: []*pb.Config{config}}, remote)
		got, err := a.ListSettings(ctx, 5, model.SettingsFilter{Scope: "matching", Kind: "flag", Query: "test"})
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if len(got) != 1 || got[0].ID != 12 || got[0].UpdatedBy.UserID != 5 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfGetSetting(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().GetConfig(ctx, &pb.GetConfigRequest{ActorId: 5, Id: 12}).Return(&pb.ConfigDetails{Config: config, Overrides: []*pb.Override{{UserId: 7, Enabled: true}}}, remote)
		got, err := a.GetSetting(ctx, 5, 12)
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.ID != 12 || len(got.Overrides) != 1 || got.Overrides[0].UserID != 7 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfCreateSetting(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().CreateConfig(ctx, &pb.CreateConfigRequest{ActorId: 5, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, ClientVisible: true, Description: "description"}).Return(config, remote)
		got, err := a.CreateSetting(ctx, 5, model.NewSetting{Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &model.NumberConstraints{Integer: true}, ClientVisible: true, Description: "description"})
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.ID != 12 || *got.RolloutPercent != 10 || !got.Constraints.Integer {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfUpdateSetting(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().UpdateConfig(ctx, &pb.UpdateConfigRequest{ActorId: 5, Id: 12, ValueJson: []byte("false"), Description: "updated", ExpectedVersion: 3}).Return(config, remote)
		got, err := a.UpdateSetting(ctx, 5, 12, model.SettingUpdate{Value: json.RawMessage("false"), Description: "updated", Version: 3})
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.ID != 12 || got.Version != 3 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfEvaluate(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().Evaluate(ctx, &pb.EvaluateRequest{ActorId: 5, ConfigId: 12, UserId: 7}).Return(&pb.EvaluateResponse{UserId: 7, Enabled: true, Reason: "included", FlagVersion: 3, ConfigRevision: 9, Bucket: rpcPtr(int32(2)), Threshold: rpcPtr(int32(10)), Source: "saved_configuration"}, remote)
		got, err := a.Evaluate(ctx, 5, 12, 7)
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.UserID != 7 || !got.Enabled || got.ConfigRevision != 9 || *got.Bucket != 2 || got.Source != "saved_configuration" {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfSetOverride(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().SetOverride(ctx, &pb.SetOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7, Email: "user@example.com", Enabled: true}).Return(&pb.Override{UserId: 7, Email: "user@example.com", Enabled: true, CreatedBy: &pb.UserRef{UserId: 5}}, remote)
		got, err := a.SetOverride(ctx, 5, 12, 7, "user@example.com", true)
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.UserID != 7 || !got.Enabled || got.CreatedBy.UserID != 5 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfHistory(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().ListHistory(ctx, &pb.ListHistoryRequest{ActorId: 5, ConfigId: rpcPtr(int64(12)), BeforeId: rpcPtr(int64(100)), Limit: 2}).Return(&pb.ListHistoryResponse{Items: []*pb.HistoryEntry{{Id: 90, ConfigId: rpcPtr(int64(12)), Key: "matching.test", Action: "update", Actor: &pb.UserRef{UserId: 5}, BeforeJson: []byte("false"), AfterJson: []byte("true"), RevertedFrom: rpcPtr(int64(80))}}, NextBeforeId: rpcPtr(int64(90))}, remote)
		got, err := a.History(ctx, 5, model.SettingHistoryQuery{ConfigID: rpcPtr(int64(12)), BeforeID: rpcPtr(int64(100)), Limit: 2})
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if len(got.Items) != 1 || got.Items[0].ID != 90 || *got.NextBeforeID != 90 || got.Items[0].Actor.UserID != 5 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfRevertHistory(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().RevertHistory(ctx, &pb.RevertHistoryRequest{ActorId: 5, HistoryId: 90, ExpectedVersion: 3}).Return(config, remote)
		got, err := a.RevertHistory(ctx, 5, 90, 3)
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.ID != 12 {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfListAdmins(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().ListAdmins(ctx, &pb.ListAdminsRequest{ActorId: 5}).Return(&pb.ListAdminsResponse{Items: []*pb.Admin{{UserId: 7, Email: "user@example.com", GrantedBy: &pb.UserRef{UserId: 5}}, {UserId: 5}}}, remote)
		got, err := a.ListAdmins(ctx, 5)
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if len(got) != 2 || got[0].UserID != 7 || got[0].GrantedBy.UserID != 5 || got[1].GrantedBy != nil {
			t.Fatalf("result=%+v", got)
		}
	}
}
func TestOnlineConfAddAdmin(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		config := &pb.Config{Id: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: rpcPtr(int32(10)), Constraints: &pb.NumberConstraints{Integer: true}, Version: 3, UpdatedBy: &pb.UserRef{UserId: 5}}
		_ = config
		rpc.EXPECT().AddAdmin(ctx, &pb.AddAdminRequest{ActorId: 5, Email: "user@example.com"}).Return(&pb.Admin{UserId: 7, Email: "user@example.com"}, remote)
		got, err := a.AddAdmin(ctx, 5, "user@example.com")
		if !errors.Is(err, remote) {
			t.Fatal(err)
		}
		if remote != nil {
			continue
		}
		if got.UserID != 7 || got.Email != "user@example.com" {
			t.Fatalf("result=%+v", got)
		}
	}
}

func TestOnlineConfMeAndCommands(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockConfigAdminClient(gomock.NewController(t))
		a := client.NewOnlineConfAdapter(rpc)
		rpc.EXPECT().Me(ctx, &pb.MeRequest{ActorId: 5}).Return(&pb.MeResponse{IsAdmin: true, User: &pb.UserRef{UserId: 5, Email: "admin@example.com"}}, remote).Times(2)
		admin, err := a.IsAdmin(ctx, 5)
		if !errors.Is(err, remote) || remote == nil && !admin {
			t.Fatalf("%v %v", admin, err)
		}
		admin, user, err := a.Me(ctx, 5)
		if !errors.Is(err, remote) || remote == nil && (!admin || user.UserID != 5 || user.Email != "admin@example.com") {
			t.Fatalf("%v %v %v", admin, user, err)
		}
		rpc.EXPECT().DeleteConfig(ctx, &pb.DeleteConfigRequest{ActorId: 5, Id: 12, ExpectedVersion: 3}).Return(&pb.Empty{}, remote)
		if err := a.DeleteSetting(ctx, 5, 12, 3); !errors.Is(err, remote) {
			t.Fatal(err)
		}
		rpc.EXPECT().DeleteOverride(ctx, &pb.DeleteOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7}).Return(&pb.Empty{}, remote)
		if err := a.DeleteOverride(ctx, 5, 12, 7); !errors.Is(err, remote) {
			t.Fatal(err)
		}
		rpc.EXPECT().RemoveAdmin(ctx, &pb.RemoveAdminRequest{ActorId: 5, UserId: 7}).Return(&pb.Empty{}, remote)
		if err := a.RemoveAdmin(ctx, 5, 7); !errors.Is(err, remote) {
			t.Fatal(err)
		}
	}
}
