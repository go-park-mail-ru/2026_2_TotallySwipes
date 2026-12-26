package httpresponse

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"reflect"

	"github.com/mailru/easyjson"
	"github.com/mailru/easyjson/jwriter"
)

//easyjson:json
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

//easyjson:json
type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func WriteJSON(ctx context.Context, w http.ResponseWriter, status int, payload any) {

	body, err := Marshal(payload)

	if err != nil {
		slog.ErrorContext(ctx, "marshal response", "error", err)
		status = http.StatusInternalServerError
		body, _ = easyjson.Marshal(ErrorResponse{Error: ErrorBody{
			Code:    "INTERNAL_SERVER_ERROR",
			Message: "Внутренняя ошибка сервера",
		}})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if _, err := w.Write(body); err != nil {
		slog.ErrorContext(ctx, "write response", "error", err)
	}
}

func Marshal(payload any) ([]byte, error) {
	if value, ok := payload.(easyjson.Marshaler); ok {
		if v := reflect.ValueOf(payload); v.Kind() == reflect.Pointer && v.IsNil() {
			return []byte("null"), nil
		}

		// easyjson.Marshal принимает структуру с единственным nil-указателем за nil и пишет null вместо объекта.
		out := jwriter.Writer{}
		value.MarshalEasyJSON(&out)

		return out.BuildBytes()
	}

	return json.Marshal(payload)
}

func WriteError(ctx context.Context, w http.ResponseWriter, status int, code, message string, fields map[string]string) {

	WriteJSON(ctx, w, status, ErrorResponse{Error: ErrorBody{Code: code, Message: message, Fields: fields}})
}
