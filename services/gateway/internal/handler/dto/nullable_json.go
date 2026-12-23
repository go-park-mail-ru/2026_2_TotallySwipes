package dto

import (
	"bytes"
	"encoding/json"

	"github.com/mailru/easyjson/jlexer"
	"github.com/mailru/easyjson/jwriter"
)

// Для этих запросов null является значением, а не поводом пропустить поле.
// Отдельные типы обходят методы JSON и сохраняют прежнюю обработку Optional и RawMessage.
type updateProfileJSON UpdateProfileRequest
type createConfigJSON OCConfigCreateRequest
type updateConfigJSON OCConfigUpdateRequest

func decodeNullableJSON(in *jlexer.Lexer, dst any) {
	isTopLevel := in.IsStart()
	data := in.Raw()
	if isTopLevel {
		in.Consumed()
	}
	if !in.Ok() {
		return
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	in.AddError(decoder.Decode(dst))
}

func (r *UpdateProfileRequest) UnmarshalEasyJSON(in *jlexer.Lexer) {
	decodeNullableJSON(in, (*updateProfileJSON)(r))
}

func (r UpdateProfileRequest) MarshalEasyJSON(out *jwriter.Writer) {
	out.Raw(json.Marshal(updateProfileJSON(r)))
}

func (r *UpdateProfileRequest) UnmarshalJSON(data []byte) error {
	in := jlexer.Lexer{Data: data}
	r.UnmarshalEasyJSON(&in)
	in.Consumed()
	return in.Error()
}

func (r UpdateProfileRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(updateProfileJSON(r))
}

func (r *OCConfigCreateRequest) UnmarshalEasyJSON(in *jlexer.Lexer) {
	decodeNullableJSON(in, (*createConfigJSON)(r))
}

func (r OCConfigCreateRequest) MarshalEasyJSON(out *jwriter.Writer) {
	out.Raw(json.Marshal(createConfigJSON(r)))
}

func (r *OCConfigCreateRequest) UnmarshalJSON(data []byte) error {
	in := jlexer.Lexer{Data: data}
	r.UnmarshalEasyJSON(&in)
	in.Consumed()
	return in.Error()
}

func (r OCConfigCreateRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(createConfigJSON(r))
}

func (r *OCConfigUpdateRequest) UnmarshalEasyJSON(in *jlexer.Lexer) {
	decodeNullableJSON(in, (*updateConfigJSON)(r))
}

func (r OCConfigUpdateRequest) MarshalEasyJSON(out *jwriter.Writer) {
	out.Raw(json.Marshal(updateConfigJSON(r)))
}

func (r *OCConfigUpdateRequest) UnmarshalJSON(data []byte) error {
	in := jlexer.Lexer{Data: data}
	r.UnmarshalEasyJSON(&in)
	in.Consumed()
	return in.Error()
}

func (r OCConfigUpdateRequest) MarshalJSON() ([]byte, error) {
	return json.Marshal(updateConfigJSON(r))
}
