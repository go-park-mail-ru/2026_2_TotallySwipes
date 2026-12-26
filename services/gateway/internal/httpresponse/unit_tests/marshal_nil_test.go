package httpresponse_test

import (
	"testing"

	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/httpresponse"
)

func TestMarshalNilPointers(t *testing.T) {
	var missing *dto.LocationResponse

	for _, tc := range []struct {
		name    string
		payload any
		want    string
	}{
		{name: "struct with nil pointer field", payload: dto.LocationResponse{}, want: `{"location":null}`},
		{name: "pointer to struct", payload: &dto.LocationResponse{}, want: `{"location":null}`},
		{name: "nil pointer", payload: missing, want: "null"},
		{name: "nil", payload: nil, want: "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := httpresponse.Marshal(tc.payload)

			if err != nil || string(got) != tc.want {
				t.Fatalf("got %s, %v; want %s", got, err, tc.want)
			}
		})
	}
}
