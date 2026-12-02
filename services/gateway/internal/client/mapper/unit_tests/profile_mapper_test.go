package mapper_test

import (
	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/handler/dto"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"dating-app/services/gateway/internal/model"
)

func TestProfileMissingFromProtoToDTO(t *testing.T) {

	for _, missing := range [][]string{{"photos", "new_required_field"}, {}, nil} {

		profile, err := mapper.ProfileFromProto(&profilepb.Profile{UserId: 7, Missing: missing})

		if err != nil {
			t.Fatal(err)
		}

		response := dto.NewProfileResponse(profile, time.Now())
		want := append([]string{}, missing...)

		if !reflect.DeepEqual(response.Missing, want) {
			t.Fatalf("missing=%v want=%v", response.Missing, want)
		}

		data, err := json.Marshal(response)

		if err != nil {
			t.Fatal(err)
		}

		if len(missing) == 0 && !strings.Contains(string(data), `"missing":[]`) {
			t.Fatalf("expected empty missing array: %s", data)
		}
	}
}

func TestProfilePatchPreservesClearAndOmittedFields(t *testing.T) {

	work := "Developer"
	tags := []string{}
	request, err := mapper.ProfilePatchToProto(7, &model.ProfilePatch{
		AboutMe: model.Optional[string]{Set: true},
		Work:    model.Optional[string]{Set: true, Value: &work},
		Tags:    &tags,
	})

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(request.GetUpdateMask().GetPaths(), []string{"about_me", "work", "tags"}) {
		t.Fatalf("unexpected mask: %v", request.GetUpdateMask())
	}

	if request.GetFields().AboutMe != nil || request.GetFields().Name != nil || request.GetFields().GetWork() != work || len(request.GetFields().GetTags()) != 0 {
		t.Fatalf("unexpected patch: %v", request.GetFields())
	}
}

func TestSearchFilterRoundTrip(t *testing.T) {

	original := model.SearchFilter{Sex: model.SearchSexAll, AgeFrom: 18, AgeTo: 100}
	result, err := mapper.SearchFilterFromProto(mapper.SearchFilterToProto(original))

	if err != nil || *result != original {
		t.Fatalf("unexpected filter: %+v, %v", result, err)
	}

	if _, err := mapper.SearchFilterFromProto(nil); err == nil {
		t.Fatal("expected missing filter error")
	}
}

func TestSwipeMapping(t *testing.T) {

	if _, err := mapper.SwipeToProto(&model.Swipe{Action: "unknown"}); err == nil {
		t.Fatal("expected unknown action error")
	}

	if _, err := mapper.SwipeToProto(nil); err == nil {
		t.Fatal("expected missing swipe error")
	}
}
