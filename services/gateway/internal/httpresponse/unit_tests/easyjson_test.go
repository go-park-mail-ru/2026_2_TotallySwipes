package httpresponse_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/services/gateway/internal/httpresponse"
	"github.com/mailru/easyjson/jwriter"
)

type easyPayload struct{ fail bool }

func (p easyPayload) MarshalEasyJSON(out *jwriter.Writer) {
	if p.fail {
		out.Error = errors.New("serialization failed")
		return
	}
	out.RawString(`{"source":"easyjson"}`)
}

func (easyPayload) MarshalJSON() ([]byte, error) {
	return nil, errors.New("standard marshaler must not run")
}

func TestWriteJSONUsesEasyJSON(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpresponse.WriteJSON(context.Background(), recorder, http.StatusCreated, easyPayload{})
	if recorder.Code != http.StatusCreated || recorder.Body.String() != `{"source":"easyjson"}` || recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("response: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestWriteJSONSerializationFailure(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpresponse.WriteJSON(context.Background(), recorder, http.StatusOK, easyPayload{fail: true})
	var response httpresponse.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusInternalServerError || response.Error.Code != "INTERNAL_SERVER_ERROR" || strings.Contains(recorder.Body.String(), "serialization failed") {
		t.Fatalf("response: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestWriteErrorOmitsEmptyFields(t *testing.T) {
	recorder := httptest.NewRecorder()
	httpresponse.WriteError(context.Background(), recorder, http.StatusBadRequest, "VALIDATION_ERROR", "Проверьте поля", nil)
	if strings.Contains(recorder.Body.String(), `"fields"`) || recorder.Code != http.StatusBadRequest {
		t.Fatalf("response: %d %s", recorder.Code, recorder.Body.String())
	}
}
