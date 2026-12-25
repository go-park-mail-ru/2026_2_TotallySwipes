package dto_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"dating-app/services/gateway/internal/handler/dto"
	"github.com/mailru/easyjson"
)

func TestMarshalJSONContract(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value easyjson.Marshaler
		want  string
	}{
		{"auth", dto.AuthResponse{UserID: 7, Missing: []string{}}, `{"user_id":7,"missing":[]}`},
		{"photos empty", dto.PhotosResponse{Photos: []dto.PhotoResponse{}}, `{"photos":[]}`},
		{"photos null", dto.PhotosResponse{}, `{"photos":null}`},
		{"money", dto.MoneyResponse{Value: "150.00", Currency: "RUB"}, `{"value":"150.00","currency":"RUB"}`},
		{"event payload", dto.ChatEvent{Type: "match.created", EventID: "evt-1", Data: dto.MatchCreatedData{MatchID: 12, CreationReason: "super_like"}}, `{"type":"match.created","event_id":"evt-1","data":{"match_id":12,"creation_reason":"super_like"}}`},
		{"command result", dto.ChatCommandResult{Type: "command.result", RequestID: "req-1", Data: dto.SuperlikesBalanceResponse{Balance: 3, Version: 2}}, `{"type":"command.result","request_id":"req-1","data":{"balance":3,"version":2}}`},
		{"scopes", dto.OCScopesResponse{Items: []dto.OCScope{}}, `{"items":[]}`},
		{"raw config", dto.OCClientConfig{Revision: 1, Flags: map[string]bool{"map": false}, Config: map[string]json.RawMessage{"limit": json.RawMessage("6"), "optional": json.RawMessage("null")}}, `{"revision":1,"flags":{"map":false},"config":{"limit":6,"optional":null}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := easyjson.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err = json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %s; want %s", data, tc.want)
			}
		})
	}
}

func TestUnmarshalRejectsMalformedRequests(t *testing.T) {
	for _, raw := range []string{``, `{`, `[]`, `{"email":42}`, `{"unknown":true}`, `{} {}`, `{} trailing`} {
		var request dto.LoginRequest
		if err := easyjson.Unmarshal([]byte(raw), &request); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestUnmarshalProfileOptionalFields(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		set   bool
		value *string
	}{
		{raw: `{}`},
		{raw: `{"about_me":null}`, set: true},
		{raw: `{"about_me":"hello"}`, set: true, value: func() *string { s := "hello"; return &s }()},
	} {
		var request dto.UpdateProfileRequest
		if err := easyjson.Unmarshal([]byte(tc.raw), &request); err != nil {
			t.Fatal(err)
		}
		if request.AboutMe.Set != tc.set || !reflect.DeepEqual(request.AboutMe.Value, tc.value) {
			t.Fatalf("%s: %+v", tc.raw, request.AboutMe)
		}
	}
	for _, raw := range []string{`{"unknown":null}`, `{"height":"tall"}`, `{} {}`} {
		var request dto.UpdateProfileRequest
		if err := easyjson.Unmarshal([]byte(raw), &request); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestUnmarshalOnlineConfNullValue(t *testing.T) {
	var request dto.OCConfigUpdateRequest
	if err := easyjson.Unmarshal([]byte(`{"value":null,"client_visible":false,"description":"","version":1}`), &request); err != nil {
		t.Fatal(err)
	}
	if string(request.Value) != "null" || len(request.MissingFields()) != 0 {
		t.Fatalf("lost explicit null: %+v", request)
	}
	var missing dto.OCConfigUpdateRequest
	if err := easyjson.Unmarshal([]byte(`{"client_visible":false,"description":"","version":1}`), &missing); err != nil {
		t.Fatal(err)
	}
	if _, exists := missing.MissingFields()["value"]; !exists {
		t.Fatal("missing value must differ from null")
	}
}

func TestUnmarshalWebhookAllowsProviderFields(t *testing.T) {
	var request dto.PaymentNotificationRequest
	data := []byte(`{"type":"notification","event":"payment.succeeded","object":{"id":"payment-1","status":"succeeded","paid":true,"amount":{"value":"150.00","currency":"RUB"}},"extra":null}`)
	if err := easyjson.Unmarshal(data, &request); err != nil || !request.Valid() {
		t.Fatalf("got %+v, %v", request, err)
	}
	if err := easyjson.Unmarshal(append(data, []byte(` {}`)...), &request); err == nil {
		t.Fatal("accepted trailing JSON")
	}
}

func TestUnmarshalWebSocketCommand(t *testing.T) {
	var command dto.ChatCommand
	if err := easyjson.Unmarshal([]byte(`{"type":"message.send","request_id":"req-1","data":{"chat_id":"42","client_message_id":"msg-1","text":"Привет"}}`), &command); err != nil {
		t.Fatal(err)
	}
	parsed, err := dto.ParseChatCommandData(command)
	if err != nil || parsed == nil {
		t.Fatalf("command failed: %+v, %v", parsed, err)
	}
}
