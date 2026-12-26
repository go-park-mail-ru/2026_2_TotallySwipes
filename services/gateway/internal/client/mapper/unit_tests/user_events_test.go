package mapper_test

import (
	"reflect"
	"strings"
	"testing"

	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/model"
)

func TestUserEventsFromProto(t *testing.T) {

	for _, tc := range []struct {
		name  string
		event *chatpb.ChatEvent
		want  model.ChatEventPayload
	}{
		{
			name: "balance", want: model.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			event: &chatpb.ChatEvent{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{
				SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7, Version: 14},
			}},
		},
		{
			name: "zero balance", want: model.SuperlikesBalanceUpdated{Balance: 0, Version: 15},
			event: &chatpb.ChatEvent{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{
				SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 0, Version: 15},
			}},
		},
		{
			name: "match", want: model.MatchCreated{MatchID: 123, CreationReason: "super_like"},
			event: &chatpb.ChatEvent{Payload: &chatpb.ChatEvent_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "super_like"},
			}},
		},
		{
			name: "mutual match", want: model.MatchCreated{MatchID: 123, CreationReason: "mutial_like"},
			event: &chatpb.ChatEvent{Payload: &chatpb.ChatEvent_MatchCreated{
				MatchCreated: &chatpb.MatchCreated{MatchId: 123, CreationReason: "mutial_like"},
			}},
		},
	} {

		t.Run(tc.name, func(t *testing.T) {

			tc.event.EventId = "46d8e56a-b78d-446d-939c-35e965e575be"
			got, err := mapper.ChatEventFromProto(tc.event)

			if err != nil || got == nil || got.EventID != tc.event.EventId || !reflect.DeepEqual(got.Payload, tc.want) {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestUserEventsRejectInvalidPayload(t *testing.T) {

	for _, event := range []*chatpb.ChatEvent{
		{Payload: (*chatpb.ChatEvent_SuperlikesBalanceUpdated)(nil)},
		{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{}},
		{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: -1, Version: 1}}},
		{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Balance: 7}}},
		{Payload: &chatpb.ChatEvent_SuperlikesBalanceUpdated{SuperlikesBalanceUpdated: &chatpb.SuperlikesBalanceUpdated{Version: -1}}},
		{Payload: (*chatpb.ChatEvent_MatchCreated)(nil)},
		{Payload: &chatpb.ChatEvent_MatchCreated{}},
		{Payload: &chatpb.ChatEvent_MatchCreated{MatchCreated: &chatpb.MatchCreated{}}},
		{Payload: &chatpb.ChatEvent_MatchCreated{MatchCreated: &chatpb.MatchCreated{MatchId: -1}}},
	} {
		got, err := mapper.ChatEventFromProto(event)

		if got != nil || err == nil || !strings.HasPrefix(err.Error(), "proto: ") {
			t.Fatalf("invalid event accepted: %+v, %v", got, err)
		}
	}
}
