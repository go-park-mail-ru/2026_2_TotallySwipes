package grpc_test

import (
	"context"
	"dating-app/pkg/onlineconf"
	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	delivery "dating-app/services/onlineconf/internal/delivery/grpc"
	"dating-app/services/onlineconf/internal/model"
	"encoding/json"
	"errors"
	"go.uber.org/mock/gomock"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }
func TestMe(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().Me(ctx, int64(5)).Return(true, model.UserRef{UserID: 5, Email: "admin@example.com"}, nil)
		out, err := h.Me(ctx, &pb.MeRequest{ActorId: 5})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetIsAdmin() && out.GetUser().GetUserId() == 5 && out.GetUser().GetEmail() == "admin@example.com") {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().Me(ctx, int64(5)).Return(false, model.UserRef{}, model.ErrNotAdmin)
		out, err := h.Me(ctx, &pb.MeRequest{ActorId: 5})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.Me(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestListConfigs(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListConfigs(ctx, int64(5), model.ListFilter{Scope: "matching", Kind: "flag", Query: "test"}).Return([]model.Config{config}, nil)
		out, err := h.ListConfigs(ctx, &pb.ListConfigsRequest{ActorId: 5, Scope: "matching", Kind: "flag", Query: "test"})
		if err != nil {
			t.Fatal(err)
		}
		if !(len(out.GetItems()) == 1 && out.GetItems()[0].GetId() == 12) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListConfigs(ctx, int64(5), model.ListFilter{Scope: "matching", Kind: "flag", Query: "test"}).Return(nil, model.ErrNotAdmin)
		out, err := h.ListConfigs(ctx, &pb.ListConfigsRequest{ActorId: 5, Scope: "matching", Kind: "flag", Query: "test"})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.ListConfigs(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestGetConfig(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().GetConfig(ctx, int64(5), int64(12)).Return(&config, []model.Override{override}, nil)
		out, err := h.GetConfig(ctx, &pb.GetConfigRequest{ActorId: 5, Id: 12})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetConfig().GetId() == 12 && len(out.GetOverrides()) == 1 && out.GetOverrides()[0].GetUserId() == 7) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().GetConfig(ctx, int64(5), int64(12)).Return(nil, nil, model.ErrNotAdmin)
		out, err := h.GetConfig(ctx, &pb.GetConfigRequest{ActorId: 5, Id: 12})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.GetConfig(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestCreateConfig(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().CreateConfig(ctx, int64(5), model.NewConfig{Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Description: "test", Constraints: &model.NumberConstraints{Integer: true}}).Return(&config, nil)
		out, err := h.CreateConfig(ctx, &pb.CreateConfigRequest{ActorId: 5, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: ptr(int32(10)), Description: " test ", Constraints: &pb.NumberConstraints{Integer: true}})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetId() == 12 && out.GetRolloutPercent() == 10 && out.GetConstraints().GetInteger()) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().CreateConfig(ctx, int64(5), model.NewConfig{Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Description: "test", Constraints: &model.NumberConstraints{Integer: true}}).Return(nil, model.ErrNotAdmin)
		out, err := h.CreateConfig(ctx, &pb.CreateConfigRequest{ActorId: 5, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", ValueJson: []byte("true"), RolloutPercent: ptr(int32(10)), Description: " test ", Constraints: &pb.NumberConstraints{Integer: true}})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.CreateConfig(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestUpdateConfig(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().UpdateConfig(ctx, int64(5), int64(12), model.ConfigUpdate{ExpectedVersion: 3, Value: json.RawMessage("false"), Description: "changed"}).Return(&config, nil)
		out, err := h.UpdateConfig(ctx, &pb.UpdateConfigRequest{ActorId: 5, Id: 12, ExpectedVersion: 3, ValueJson: []byte("false"), Description: " changed "})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetId() == 12 && out.GetVersion() == 3) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().UpdateConfig(ctx, int64(5), int64(12), model.ConfigUpdate{ExpectedVersion: 3, Value: json.RawMessage("false"), Description: "changed"}).Return(nil, model.ErrNotAdmin)
		out, err := h.UpdateConfig(ctx, &pb.UpdateConfigRequest{ActorId: 5, Id: 12, ExpectedVersion: 3, ValueJson: []byte("false"), Description: " changed "})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.UpdateConfig(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestDeleteConfig(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().DeleteConfig(ctx, int64(5), int64(12), 3).Return(nil)
		out, err := h.DeleteConfig(ctx, &pb.DeleteConfigRequest{ActorId: 5, Id: 12, ExpectedVersion: 3})
		if err != nil {
			t.Fatal(err)
		}
		if !(out != nil) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().DeleteConfig(ctx, int64(5), int64(12), 3).Return(model.ErrNotAdmin)
		out, err := h.DeleteConfig(ctx, &pb.DeleteConfigRequest{ActorId: 5, Id: 12, ExpectedVersion: 3})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.DeleteConfig(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestSetOverride(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().SetOverride(ctx, int64(5), int64(12), int64(7), "user@example.com", true).Return(&override, nil)
		out, err := h.SetOverride(ctx, &pb.SetOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7, Email: " user@example.com ", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetUserId() == 7 && out.GetEnabled() && out.GetCreatedBy().GetUserId() == 5) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().SetOverride(ctx, int64(5), int64(12), int64(7), "user@example.com", true).Return(nil, model.ErrNotAdmin)
		out, err := h.SetOverride(ctx, &pb.SetOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7, Email: " user@example.com ", Enabled: true})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.SetOverride(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestDeleteOverride(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().DeleteOverride(ctx, int64(5), int64(12), int64(7)).Return(nil)
		out, err := h.DeleteOverride(ctx, &pb.DeleteOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7})
		if err != nil {
			t.Fatal(err)
		}
		if !(out != nil) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().DeleteOverride(ctx, int64(5), int64(12), int64(7)).Return(model.ErrNotAdmin)
		out, err := h.DeleteOverride(ctx, &pb.DeleteOverrideRequest{ActorId: 5, ConfigId: 12, UserId: 7})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.DeleteOverride(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestEvaluate(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().Evaluate(ctx, int64(5), int64(12), int64(7)).Return(&model.EvaluateResult{UserID: 7, FlagVersion: 3, ConfigRevision: 9, EvaluatedAt: now, Result: onlineconf.Result{Enabled: true, Reason: "rollout", Bucket: ptr(2), Threshold: ptr(10)}}, nil)
		out, err := h.Evaluate(ctx, &pb.EvaluateRequest{ActorId: 5, ConfigId: 12, UserId: 7})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetUserId() == 7 && out.GetBucket() == 2 && out.GetThreshold() == 10 && out.GetConfigRevision() == 9 && out.GetSource() == model.SourceSavedConfiguration) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().Evaluate(ctx, int64(5), int64(12), int64(7)).Return(nil, model.ErrNotAdmin)
		out, err := h.Evaluate(ctx, &pb.EvaluateRequest{ActorId: 5, ConfigId: 12, UserId: 7})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.Evaluate(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestListHistory(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListHistory(ctx, int64(5), ptr(int64(12)), ptr(int64(100)), 2).Return([]model.HistoryEntry{{ID: 90, ConfigID: ptr(int64(12)), Key: "matching.test", Action: model.ActionUpdate, Before: json.RawMessage("false"), After: json.RawMessage("true"), Actor: config.UpdatedBy, CreatedAt: now, RevertedFrom: ptr(int64(80))}}, ptr(int64(90)), nil)
		out, err := h.ListHistory(ctx, &pb.ListHistoryRequest{ActorId: 5, ConfigId: ptr(int64(12)), BeforeId: ptr(int64(100)), Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetNextBeforeId() == 90 && len(out.GetItems()) == 1 && out.GetItems()[0].GetRevertedFrom() == 80) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListHistory(ctx, int64(5), ptr(int64(12)), ptr(int64(100)), 2).Return(nil, nil, model.ErrNotAdmin)
		out, err := h.ListHistory(ctx, &pb.ListHistoryRequest{ActorId: 5, ConfigId: ptr(int64(12)), BeforeId: ptr(int64(100)), Limit: 2})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.ListHistory(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestRevertHistory(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().RevertHistory(ctx, int64(5), int64(90), 3).Return(&config, nil)
		out, err := h.RevertHistory(ctx, &pb.RevertHistoryRequest{ActorId: 5, HistoryId: 90, ExpectedVersion: 3})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetId() == 12) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().RevertHistory(ctx, int64(5), int64(90), 3).Return(nil, model.ErrNotAdmin)
		out, err := h.RevertHistory(ctx, &pb.RevertHistoryRequest{ActorId: 5, HistoryId: 90, ExpectedVersion: 3})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.RevertHistory(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestListAdmins(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListAdmins(ctx, int64(5)).Return([]model.Admin{{UserID: 7, Email: "user@example.com", GrantedBy: &config.UpdatedBy, CreatedAt: now}, {UserID: 5}}, nil)
		out, err := h.ListAdmins(ctx, &pb.ListAdminsRequest{ActorId: 5})
		if err != nil {
			t.Fatal(err)
		}
		if !(len(out.GetItems()) == 2 && out.GetItems()[0].GetGrantedBy().GetUserId() == 5 && out.GetItems()[1].GrantedBy == nil) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().ListAdmins(ctx, int64(5)).Return(nil, model.ErrNotAdmin)
		out, err := h.ListAdmins(ctx, &pb.ListAdminsRequest{ActorId: 5})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.ListAdmins(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestAddAdmin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().AddAdmin(ctx, int64(5), "user@example.com").Return(&model.Admin{UserID: 7, Email: "user@example.com"}, nil)
		out, err := h.AddAdmin(ctx, &pb.AddAdminRequest{ActorId: 5, Email: " user@example.com "})
		if err != nil {
			t.Fatal(err)
		}
		if !(out.GetUserId() == 7 && out.GetEmail() == "user@example.com") {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().AddAdmin(ctx, int64(5), "user@example.com").Return(nil, model.ErrNotAdmin)
		out, err := h.AddAdmin(ctx, &pb.AddAdminRequest{ActorId: 5, Email: " user@example.com "})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.AddAdmin(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}
func TestRemoveAdmin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = now
	config := model.Config{ID: 12, Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Constraints: &model.NumberConstraints{Integer: true}, Version: 3, CreatedAt: now, UpdatedAt: now, UpdatedBy: model.UserRef{UserID: 5, Email: "admin@example.com"}}
	_ = config
	override := model.Override{UserID: 7, Email: "user@example.com", Enabled: true, CreatedAt: now, CreatedBy: config.UpdatedBy}
	_ = override
	t.Run("success", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().RemoveAdmin(ctx, int64(5), int64(7)).Return(nil)
		out, err := h.RemoveAdmin(ctx, &pb.RemoveAdminRequest{ActorId: 5, UserId: 7})
		if err != nil {
			t.Fatal(err)
		}
		if !(out != nil) {
			t.Fatalf("response = %v", out)
		}
	})
	t.Run("service error", func(t *testing.T) {
		svc := NewMockConfigService(gomock.NewController(t))
		h := delivery.NewConfigHandler(svc)
		svc.EXPECT().RemoveAdmin(ctx, int64(5), int64(7)).Return(model.ErrNotAdmin)
		out, err := h.RemoveAdmin(ctx, &pb.RemoveAdminRequest{ActorId: 5, UserId: 7})
		if out != nil || status.Code(err) != codes.PermissionDenied {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
	t.Run("missing request", func(t *testing.T) {
		h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
		out, err := h.RemoveAdmin(ctx, nil)
		if out != nil || status.Code(err) != codes.InvalidArgument {
			t.Fatalf("response=%v error=%v", out, err)
		}
	})
}

func TestSnapshot(t *testing.T) {
	for _, name := range []string{"changed", "not modified", "unavailable", "canceled", "deadline"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if name == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if name == "deadline" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
			}
			svc := NewMockConfigService(gomock.NewController(t))
			h := delivery.NewConfigHandler(svc)
			snap := &model.Snapshot{Revision: 9, Entries: []model.SnapshotEntry{{Scope: "matching", Name: "test", Kind: "flag", ValueType: "bool", Value: json.RawMessage("true"), RolloutPercent: ptr(10), Include: []int64{7}}, {Scope: "gateway", Name: "count", Kind: "config", ValueType: "number", Value: json.RawMessage("2")}}}
			var remote error
			want := codes.OK
			if name == "unavailable" {
				remote = errors.New("database secret")
				want = codes.Unavailable
			}
			if ctx.Err() != nil {
				remote = ctx.Err()
				want = status.Code(status.FromContextError(ctx.Err()).Err())
			}
			svc.EXPECT().Snapshot(ctx, []string{"matching.test"}, false).Return(snap, remote)
			req := &pb.GetSnapshotRequest{Keys: []string{"matching.test"}}
			if name == "not modified" {
				req.KnownRevision = 9
			}
			out, err := h.GetSnapshot(ctx, req)
			if status.Code(err) != want {
				t.Fatalf("error=%v", err)
			}
			if want != codes.OK {
				if out != nil {
					t.Fatal(out)
				}
				return
			}
			if out.Revision != 9 || out.NotModified != (name == "not modified") {
				t.Fatal(out)
			}
			if name == "changed" && (len(out.Entries) != 2 || out.Entries[0].RolloutPercent != 10 || out.Entries[0].Include[0] != 7) {
				t.Fatal(out)
			}
		})
	}
	h := delivery.NewConfigHandler(NewMockConfigService(gomock.NewController(t)))
	for _, req := range []*pb.GetSnapshotRequest{nil, {Keys: make([]string, 101)}, {Keys: []string{"test"}, ClientVisibleOnly: true}} {
		if _, err := h.GetSnapshot(context.Background(), req); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
}
func TestErrorDetails(t *testing.T) {
	for _, tc := range []struct {
		err    error
		code   codes.Code
		reason string
	}{
		{model.ErrNotAdmin, codes.PermissionDenied, "FORBIDDEN"}, {model.ErrUserNotFound, codes.NotFound, "USER_NOT_FOUND"},
		{model.ErrNotFound, codes.NotFound, "NOT_FOUND"}, {model.ErrAlreadyExists, codes.AlreadyExists, "ALREADY_EXISTS"},
		{model.ErrVersionConflict, codes.Aborted, "VERSION_CONFLICT"}, {model.ErrNotAFlag, codes.FailedPrecondition, "NOT_A_FLAG"},
		{model.ErrTooManyOverride, codes.FailedPrecondition, "TOO_MANY_OVERRIDES"}, {model.ErrLastAdmin, codes.FailedPrecondition, "LAST_ADMIN"},
		{model.ErrNotRevertible, codes.FailedPrecondition, "NOT_REVERTIBLE"}, {model.Invalid("name", "bad name"), codes.InvalidArgument, "VALIDATION_ERROR"},
		{context.Canceled, codes.Canceled, ""}, {context.DeadlineExceeded, codes.DeadlineExceeded, ""}, {errors.New("secret"), codes.Internal, ""},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			svc := NewMockConfigService(gomock.NewController(t))
			svc.EXPECT().RemoveAdmin(gomock.Any(), int64(5), int64(7)).Return(tc.err)
			_, err := delivery.NewConfigHandler(svc).RemoveAdmin(context.Background(), &pb.RemoveAdminRequest{ActorId: 5, UserId: 7})
			st := status.Convert(err)
			if st.Code() != tc.code {
				t.Fatal(err)
			}
			if tc.reason != "" {
				if len(st.Details()) != 1 {
					t.Fatal(st)
				}
				info, ok := st.Details()[0].(*errdetails.ErrorInfo)
				if !ok || info.Reason != tc.reason || info.Domain != "onlineconf" {
					t.Fatal(st)
				}
				if tc.reason == "VALIDATION_ERROR" && info.Metadata["field"] != "name" {
					t.Fatal(info)
				}
			}
			if tc.code == codes.Internal && st.Message() != "internal onlineconf error" {
				t.Fatal(st)
			}
		})
	}
}
