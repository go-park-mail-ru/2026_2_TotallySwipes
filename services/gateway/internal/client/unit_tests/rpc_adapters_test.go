package client_test

import (
	"context"
	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"
	"errors"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"io"
	"testing"
	"time"
)

func rpcPtr[T any](v T) *T { return &v }

var errRPCFailure = errors.New("rpc unavailable")

func TestRPCProfileGetShortProfile(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.GetShortProfileResponse{UserId: 7, Missing: []string{"name"}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetShortProfileResponse)(nil)
			}
			rpc.EXPECT().GetShortProfile(ctx, &profilepb.GetShortProfileRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.GetShortProfile(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || len(got.Missing) != 1 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCProfileGetMyProfile(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.GetMyProfileResponse{Profile: &profilepb.Profile{UserId: 7, Name: rpcPtr("Anna")}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetMyProfileResponse)(nil)
			}
			rpc.EXPECT().GetMyProfile(ctx, &profilepb.GetMyProfileRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.GetMyProfile(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || *got.CurrentVersion.Name != "Anna" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCProfileUpdateProfile(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.UpdateProfileResponse{Profile: &profilepb.Profile{UserId: 7, Name: rpcPtr("Anna")}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.UpdateProfileResponse)(nil)
			}
			rpc.EXPECT().UpdateProfile(ctx, &profilepb.UpdateProfileRequest{UserId: 7, Fields: &profilepb.ProfileFields{Name: rpcPtr("Anna")}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}}}).Return(response, remote)
			got, err := adapter.UpdateProfile(ctx, 7, &model.ProfilePatch{Name: rpcPtr("Anna")})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || *got.CurrentVersion.Name != "Anna" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCProfileAddPhoto(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.AddPhotoResponse{Photos: []*profilepb.Photo{{Id: 8, Url: "photo"}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.AddPhotoResponse)(nil)
			}
			rpc.EXPECT().AddPhoto(ctx, &profilepb.AddPhotoRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.AddPhoto(ctx, 7, model.PhotoUpload{})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].ID != 8 || got[0].Position != 1 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCProfileDeletePhoto(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.DeletePhotoResponse{Photos: []*profilepb.Photo{{Id: 9, Url: "other"}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.DeletePhotoResponse)(nil)
			}
			rpc.EXPECT().DeletePhoto(ctx, &profilepb.DeletePhotoRequest{UserId: 7, PhotoId: 8}).Return(response, remote)
			got, err := adapter.DeletePhoto(ctx, 7, 8)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].ID != 9 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCProfileReorderPhotos(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewProfileAdapter(rpc)
			response := &profilepb.ReorderPhotosResponse{Photos: []*profilepb.Photo{{Id: 9}, {Id: 8}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.ReorderPhotosResponse)(nil)
			}
			rpc.EXPECT().ReorderPhotos(ctx, &profilepb.ReorderPhotosRequest{UserId: 7, PhotoIds: []int64{9, 8}}).Return(response, remote)
			got, err := adapter.ReorderPhotos(ctx, 7, []int64{9, 8})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[0].ID != 9 || got[1].Position != 2 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCLocationPreviewLocation(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewLocationAdapter(rpc)
			response := &profilepb.PreviewLocationResponse{PreviewId: "preview", City: "Moscow"}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.PreviewLocationResponse)(nil)
			}
			rpc.EXPECT().PreviewLocation(ctx, &profilepb.PreviewLocationRequest{UserId: 7, Coordinates: &profilepb.Coordinates{Latitude: rpcPtr(55.0), Longitude: rpcPtr(37.0)}}).Return(response, remote)
			got, err := adapter.GetLocationPreview(ctx, 7, &model.Coordinates{Latitude: 55, Longitude: 37})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !(got.UserID == 7 && got.PreviewID == "preview" && got.Address.City == "Moscow" && got.Coordinates.Latitude == 55) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCLocationSaveLocation(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewLocationAdapter(rpc)
			response := &profilepb.SaveLocationResponse{Location: &profilepb.Location{City: "Moscow", Coordinates: &profilepb.Coordinates{Latitude: rpcPtr(55.0), Longitude: rpcPtr(37.0)}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.SaveLocationResponse)(nil)
			}
			rpc.EXPECT().SaveLocation(ctx, &profilepb.SaveLocationRequest{UserId: 7, PreviewId: "preview"}).Return(response, remote)
			got, err := adapter.SaveLocation(ctx, 7, "preview")
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !(got.UserID == 7 && got.City == "Moscow" && got.Coordinates.Longitude == 37) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCLocationGetLocation(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewLocationAdapter(rpc)
			response := &profilepb.GetLocationResponse{Location: &profilepb.Location{City: "Moscow", Coordinates: &profilepb.Coordinates{Latitude: rpcPtr(55.0), Longitude: rpcPtr(37.0)}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetLocationResponse)(nil)
			}
			rpc.EXPECT().GetLocation(ctx, &profilepb.GetLocationRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.GetLocation(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || got.City != "Moscow" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCFilterGetSearchFilter(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewFilterAdapter(rpc)
			response := &profilepb.GetSearchFilterResponse{Filter: &profilepb.SearchFilter{Sex: rpcPtr("any"), AgeFrom: rpcPtr(int32(18)), AgeTo: rpcPtr(int32(35))}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetSearchFilterResponse)(nil)
			}
			rpc.EXPECT().GetSearchFilter(ctx, &profilepb.GetSearchFilterRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.Get(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.AgeFrom != 18 || got.AgeTo != 35 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCFilterSetSearchFilter(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewFilterAdapter(rpc)
			response := &profilepb.SetSearchFilterResponse{Filter: &profilepb.SearchFilter{Sex: rpcPtr("any"), AgeFrom: rpcPtr(int32(18)), AgeTo: rpcPtr(int32(35))}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.SetSearchFilterResponse)(nil)
			}
			rpc.EXPECT().SetSearchFilter(ctx, &profilepb.SetSearchFilterRequest{UserId: 7, Filter: &profilepb.SearchFilter{Sex: rpcPtr("any"), AgeFrom: rpcPtr(int32(18)), AgeTo: rpcPtr(int32(35))}}).Return(response, remote)
			got, err := adapter.Set(ctx, 7, model.SearchFilter{Sex: model.SearchSex("any"), AgeFrom: 18, AgeTo: 35})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.AgeFrom != 18 || got.Sex != model.SearchSex("any") {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCPsychoTestGetCurrentTest(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewPsychoTestAdapter(rpc)
			response := &profilepb.GetCurrentTestResponse{Test: &profilepb.Test{TestId: 11, Title: "test"}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetCurrentTestResponse)(nil)
			}
			rpc.EXPECT().GetCurrentTest(ctx, &profilepb.GetCurrentTestRequest{}).Return(response, remote)
			got, err := adapter.GetCurrentTest(ctx)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != 11 || got.Title != "test" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCPsychoTestGetMyTestResult(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewPsychoTestAdapter(rpc)
			response := &profilepb.GetMyTestResultResponse{Result: &profilepb.TestResult{ResultId: 11, CompletedAt: timestamppb.New(now), BigFive: &profilepb.BigFive{}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.GetMyTestResultResponse)(nil)
			}
			rpc.EXPECT().GetMyTestResult(ctx, &profilepb.GetMyTestResultRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.GetMyTestResult(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != 11 || !got.CompletedA.Equal(now) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCPsychoTestSubmitTestAnswers(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			adapter := client.NewPsychoTestAdapter(rpc)
			response := &profilepb.SubmitTestAnswersResponse{Result: &profilepb.TestResult{ResultId: 12, CompletedAt: timestamppb.New(now), BigFive: &profilepb.BigFive{}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*profilepb.SubmitTestAnswersResponse)(nil)
			}
			rpc.EXPECT().SubmitTestAnswers(ctx, &profilepb.SubmitTestAnswersRequest{UserId: 7, TestId: 11, Answers: []*profilepb.TestAnswer{{QuestionId: 3, Value: rpcPtr(int32(4))}}}).Return(response, remote)
			got, err := adapter.SubmitTestAnswers(ctx, 7, &model.TestAnswers{TestID: 11, Answers: []model.Answer{{QuestionID: 3, Value: 4}}})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != 12 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCMatchGetMatches(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			adapter := client.NewMatchAdapter(rpc)
			response := &matchpb.GetMatchesResponse{Total: 3, NextCursor: rpcPtr(int64(20)), Items: []*matchpb.MatchItem{{MatchId: 20, UserId: 8, CreatedAt: timestamppb.New(now)}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*matchpb.GetMatchesResponse)(nil)
			}
			rpc.EXPECT().GetMatches(ctx, &matchpb.GetMatchesRequest{UserId: 7, Limit: rpcPtr(int32(2)), Cursor: rpcPtr(int64(30)), Filter: &profilepb.MatchFilter{Name: rpcPtr("Anna")}}).Return(response, remote)
			got, err := adapter.GetMatches(ctx, 7, 2, rpcPtr(int64(30)), model.MatchFilter{Name: rpcPtr("Anna")})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != 3 || *got.NextCursor != 20 || len(got.Items) != 1 || got.Items[0].UserID != 8 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCMatchGetSummary(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			adapter := client.NewMatchAdapter(rpc)
			response := &matchpb.GetSummaryResponse{Total: 3, NewCount: 2}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*matchpb.GetSummaryResponse)(nil)
			}
			rpc.EXPECT().GetSummary(ctx, &matchpb.GetSummaryRequest{UserId: 7}).Return(response, remote)
			got, err := adapter.GetSummary(ctx, 7)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Total != 3 || got.New != 2 {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCMatchGetMatchedProfile(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			adapter := client.NewMatchAdapter(rpc)
			response := &matchpb.GetMatchedProfileResponse{MatchId: 0, Item: &matchpb.FeedItem{UserId: 8, Name: "Anna"}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*matchpb.GetMatchedProfileResponse)(nil)
			}
			rpc.EXPECT().GetMatchedProfile(ctx, &matchpb.GetMatchedProfileRequest{UserId: 7, TargetUserId: 8}).Return(response, remote)
			got, err := adapter.GetMatchedProfile(ctx, 7, 8)
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.MatchID != 0 || got.Item.UserID != 8 || got.Item.Name != "Anna" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCFeedGetNextFeed(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			adapter := client.NewFeedAdapter(rpc)
			response := &matchpb.GetNextFeedResponse{NextCursor: rpcPtr(int64(20)), Items: []*matchpb.FeedItem{{UserId: 8, Name: "Anna"}}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*matchpb.GetNextFeedResponse)(nil)
			}
			rpc.EXPECT().GetNextFeed(ctx, &matchpb.GetNextFeedRequest{UserId: 7, Limit: rpcPtr(int32(2)), Cursor: rpcPtr(int64(30))}).Return(response, remote)
			got, err := adapter.GetNextFeed(ctx, 7, 2, rpcPtr(int64(30)))
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if *got.NextCursor != 20 || len(got.Items) != 1 || got.Items[0].Name != "Anna" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCAuthLogin(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockAuthServiceClient(gomock.NewController(t))
			adapter := client.NewAuthAdapter(rpc)
			response := &authpb.LoginResponse{UserId: 7, Tokens: &authpb.Tokens{AccessToken: "access", RefreshToken: "refresh", AccessExpiresAt: timestamppb.New(now), RefreshExpiresAt: timestamppb.New(now.Add(time.Hour))}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*authpb.LoginResponse)(nil)
			}
			rpc.EXPECT().Login(ctx, &authpb.LoginRequest{Email: "a@b.com", Password: "password"}).Return(response, remote)
			got, err := adapter.Login(ctx, "a@b.com", "password")
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || got.Tokens.Access != "access" || got.Tokens.Refresh != "refresh" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCAuthRegister(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockAuthServiceClient(gomock.NewController(t))
			adapter := client.NewAuthAdapter(rpc)
			response := &authpb.RegisterResponse{UserId: 7, Tokens: &authpb.Tokens{AccessToken: "access", RefreshToken: "refresh", AccessExpiresAt: timestamppb.New(now), RefreshExpiresAt: timestamppb.New(now.Add(time.Hour))}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*authpb.RegisterResponse)(nil)
			}
			rpc.EXPECT().Register(ctx, &authpb.RegisterRequest{Email: "a@b.com", Password: "password"}).Return(response, remote)
			got, err := adapter.Register(ctx, model.RegisterInput{Email: "a@b.com", Password: "password"})
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.UserID != 7 || !got.Tokens.AccessExpiresAt.Equal(now) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}
func TestRPCAuthRefresh(t *testing.T) {
	for _, name := range []string{"success", "remote error", "invalid response"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			_ = now
			rpc := NewMockAuthServiceClient(gomock.NewController(t))
			adapter := client.NewAuthAdapter(rpc)
			response := &authpb.RefreshResponse{Tokens: &authpb.Tokens{AccessToken: "access", RefreshToken: "refresh", AccessExpiresAt: timestamppb.New(now), RefreshExpiresAt: timestamppb.New(now.Add(time.Hour))}}
			var remote error
			if name == "remote error" {
				response = nil
				remote = errRPCFailure
			}
			if name == "invalid response" {
				response = (*authpb.RefreshResponse)(nil)
			}
			rpc.EXPECT().Refresh(ctx, &authpb.RefreshRequest{RefreshToken: "refresh"}).Return(response, remote)
			got, err := adapter.Refresh(ctx, "refresh")
			if name == "remote error" {
				if !errors.Is(err, errRPCFailure) {
					t.Fatal(err)
				}
				return
			}
			if name == "invalid response" {
				if err == nil {
					t.Fatal("expected invalid-response error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Access != "access" || !got.RefreshExpiresAt.Equal(now.Add(time.Hour)) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}

func TestRPCCommands(t *testing.T) {
	for _, remote := range []error{nil, errRPCFailure} {
		ctx := context.Background()
		rpc := NewMockAuthServiceClient(gomock.NewController(t))
		a := client.NewAuthAdapter(rpc)
		rpc.EXPECT().Logout(ctx, &authpb.LogoutRequest{RefreshToken: "refresh"}).Return(&authpb.LogoutResponse{}, remote)
		if err := a.Logout(ctx, "refresh"); !errors.Is(err, remote) {
			t.Fatal(err)
		}
		rpc.EXPECT().CheckAccess(ctx, &authpb.CheckAccessRequest{UserId: 7, SessionId: "session"}).Return(&authpb.CheckAccessResponse{}, remote)
		if err := a.CheckAccess(ctx, 7, "session"); !errors.Is(err, remote) {
			t.Fatal(err)
		}
		m := NewMockMatchServiceClient(gomock.NewController(t))
		matches := client.NewMatchAdapter(m)
		m.EXPECT().MarkSeen(ctx, &matchpb.MarkSeenRequest{UserId: 7, MatchId: 20}).Return(&matchpb.MarkSeenResponse{}, remote)
		if err := matches.MarkSeen(ctx, 7, 20); !errors.Is(err, remote) {
			t.Fatal(err)
		}
	}
}
func TestRPCPhoto(t *testing.T) {
	for _, name := range []string{"success", "remote error", "missing response", "bad timestamp"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			rpc := NewMockProfileServiceClient(gomock.NewController(t))
			a := client.NewPhotoAdapter(rpc)
			response := &profilepb.GetPhotoResponse{Data: []byte("photo"), LastModified: timestamppb.New(now)}
			var remote error
			switch name {
			case "remote error":
				remote = errRPCFailure
				response = nil
			case "missing response":
				response = nil
			case "bad timestamp":
				response.LastModified = nil
			}
			rpc.EXPECT().GetPhoto(ctx, &profilepb.GetPhotoRequest{Key: "key"}).Return(response, remote)
			reader, modified, err := a.OpenPhoto(ctx, "key")
			if name != "success" {
				if err == nil {
					t.Fatal("expected error")
				}
				if remote != nil && !errors.Is(err, remote) {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			data, err := io.ReadAll(reader)
			if err != nil || string(data) != "photo" || !modified.Equal(now) {
				t.Fatalf("%q %v %v", data, modified, err)
			}
			if _, err := reader.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestRPCLocalValidation(t *testing.T) {
	ctx := context.Background()
	rpc := NewMockProfileServiceClient(gomock.NewController(t))
	if _, err := client.NewProfileAdapter(rpc).UpdateProfile(ctx, 7, nil); err == nil {
		t.Fatal("nil patch accepted")
	}
	if _, err := client.NewLocationAdapter(rpc).GetLocationPreview(ctx, 7, nil); err == nil {
		t.Fatal("nil coordinates accepted")
	}
	if _, err := client.NewPsychoTestAdapter(rpc).SubmitTestAnswers(ctx, 7, nil); err == nil {
		t.Fatal("nil answers accepted")
	}
	rpc.EXPECT().GetLocation(ctx, &profilepb.GetLocationRequest{UserId: 7}).Return(&profilepb.GetLocationResponse{}, nil)
	if got, err := client.NewLocationAdapter(rpc).GetLocation(ctx, 7); got != nil || err != nil {
		t.Fatalf("%v %v", got, err)
	}
}
func TestRPCEventSearchEventsByCity(t *testing.T) {
	for _, name := range []string{"success", "remote error", "missing state"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			id := uuid.New()
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			a := client.NewEventAdapter(rpc)
			state := &matchpb.SearchEventsState{SearchId: id.String(), City: "Moscow", Status: matchpb.SearchStatus_SEARCH_STATUS_VOTING, ExpiresAt: timestamppb.Now()}
			response := &matchpb.SearchEventsByCityResponse{State: state, Created: true}
			var remote error
			if name == "remote error" {
				remote = errRPCFailure
				response = nil
			}
			if name == "missing state" {
				response.State = nil
			}
			rpc.EXPECT().SearchEventsByCity(ctx, &matchpb.SearchEventsByCityRequest{UserId: 7, MatchId: 20, City: "Moscow"}).Return(response, remote)
			got, created, err := a.SearchEventsByCity(ctx, 7, 20, "Moscow")
			if name != "success" {
				if err == nil {
					t.Fatal("expected error")
				}
				if remote != nil && !errors.Is(err, remote) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || got.MatchID != 20 || got.SearchID != id || got.City != "Moscow" || !created {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
func TestRPCEventGetSearchEvents(t *testing.T) {
	for _, name := range []string{"success", "remote error", "missing state"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			id := uuid.New()
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			a := client.NewEventAdapter(rpc)
			state := &matchpb.SearchEventsState{SearchId: id.String(), City: "Moscow", Status: matchpb.SearchStatus_SEARCH_STATUS_VOTING, ExpiresAt: timestamppb.Now()}
			response := &matchpb.GetSearchEventsResponse{State: state}
			var remote error
			if name == "remote error" {
				remote = errRPCFailure
				response = nil
			}
			if name == "missing state" {
				response.State = nil
			}
			rpc.EXPECT().GetSearchEvents(ctx, &matchpb.GetSearchEventsRequest{UserId: 7, MatchId: 20, SearchId: id.String()}).Return(response, remote)
			got, err := a.GetSearchEvents(ctx, 7, 20, id)
			if name != "success" {
				if err == nil {
					t.Fatal("expected error")
				}
				if remote != nil && !errors.Is(err, remote) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || got.MatchID != 20 || got.SearchID != id || got.City != "Moscow" {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
func TestRPCEventSubmitResults(t *testing.T) {
	for _, name := range []string{"success", "remote error", "missing state"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			id := uuid.New()
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			a := client.NewEventAdapter(rpc)
			state := &matchpb.SearchEventsState{SearchId: id.String(), City: "Moscow", Status: matchpb.SearchStatus_SEARCH_STATUS_VOTING, ExpiresAt: timestamppb.Now()}
			response := &matchpb.SubmitResultsResponse{State: state}
			var remote error
			if name == "remote error" {
				remote = errRPCFailure
				response = nil
			}
			if name == "missing state" {
				response.State = nil
			}
			rpc.EXPECT().SubmitResults(ctx, &matchpb.SubmitResultsRequest{UserId: 7, MatchId: 20, SearchId: id.String(), LikedEventIds: []int64{3, 4}}).Return(response, remote)
			got, err := a.SubmitResults(ctx, 7, 20, id, []int64{3, 4})
			if name != "success" {
				if err == nil {
					t.Fatal("expected error")
				}
				if remote != nil && !errors.Is(err, remote) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || got.MatchID != 20 || got.SearchID != id || got.City != "Moscow" {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}

func TestRPCSwipe(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		action model.SwipeAction
		wire   matchpb.SwipeAction
	}{
		{model.SwipeLike, matchpb.SwipeAction_SWIPE_ACTION_LIKE},
		{model.SwipeDislike, matchpb.SwipeAction_SWIPE_ACTION_DISLIKE},
		{model.SwipeSuperLike, matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE},
	} {
		for _, remote := range []error{nil, errRPCFailure} {
			rpc := NewMockMatchServiceClient(gomock.NewController(t))
			rpc.EXPECT().Swipe(ctx, &matchpb.SwipeRequest{UserId: 7, TargetUserId: 8, Action: tc.wire}).Return(&matchpb.SwipeResponse{TargetUserId: 8, Action: tc.wire, Superlikes: &matchpb.SuperlikesBalance{}}, remote)
			if _, err := client.NewSwipeAdapter(rpc).Swipe(ctx, &model.Swipe{AuthorID: 7, TargetID: 8, Action: tc.action}); !errors.Is(err, remote) {
				t.Fatal(err)
			}
		}
	}
	rpc := NewMockMatchServiceClient(gomock.NewController(t))
	a := client.NewSwipeAdapter(rpc)
	for _, swipe := range []*model.Swipe{nil, {Action: model.SwipeAction("unknown")}} {
		if _, err := a.Swipe(ctx, swipe); err == nil {
			t.Fatal("invalid swipe accepted")
		}
	}
}
