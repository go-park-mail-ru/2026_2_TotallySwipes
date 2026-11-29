package service

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"dating-app/pkg/onlineconf"
	"dating-app/services/onlineconf/internal/model"
)

const maxRolloutPercent = 100

var nameRe = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// keyValidators проверяют значения ключей, которые читает продукт: constraints админ может снять
var keyValidators = map[string]func(raw json.RawMessage) error{
	"profile.max_photos":            intRange(1, MaxPhotos),
	"profile.photo_upload_policy":   validatePhotoUploadPolicy,
	"matching.timepad_events_limit": intRange(1, MaxTimepadEventsLimit),
}

var SupportedPhotoMIME = []string{"image/jpeg", "image/png", "image/webp"}

const (
	// MaxPhotoFileSizeMB совпадает с validate.PhotoMaxSize в gateway
	MaxPhotoFileSizeMB = 5
	// MaxPhotos совпадает с validate.PhotoOrderMaxLen в gateway и CHECK photo_position_valid
	MaxPhotos = 20
	// MaxTimepadEventsLimit совпадает с потолком в matching
	MaxTimepadEventsLimit = 30
)

func intRange(lo, hi int64) func(raw json.RawMessage) error {

	return func(raw json.RawMessage) error {

		n, err := strconv.ParseInt(string(raw), 10, 64)

		if err != nil || n < lo || n > hi {
			return model.Invalid("value", fmt.Sprintf("значение должно быть целым числом от %d до %d", lo, hi))
		}

		return nil
	}
}

func validatePhotoUploadPolicy(raw json.RawMessage) error {

	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	var p struct {
		MaxFileSizeMB    *json.Number `json:"max_file_size_mb"`
		AllowedMimeTypes *[]string    `json:"allowed_mime_types"`
	}

	if err := dec.Decode(&p); err != nil {
		return model.Invalid("value", "допустимы только поля max_file_size_mb и allowed_mime_types")
	}

	// целый литерал: gateway читает поле в int64, 3.0 там не разберётся
	if p.MaxFileSizeMB == nil || intRange(1, MaxPhotoFileSizeMB)(json.RawMessage(*p.MaxFileSizeMB)) != nil {
		return model.Invalid("value", fmt.Sprintf("max_file_size_mb — целое от 1 до %d", MaxPhotoFileSizeMB))
	}

	if p.AllowedMimeTypes == nil || len(*p.AllowedMimeTypes) == 0 {
		return model.Invalid("value", "allowed_mime_types — непустой массив")
	}

	seen := map[string]bool{}

	for _, m := range *p.AllowedMimeTypes {
		if !slices.Contains(SupportedPhotoMIME, m) {
			return model.Invalid("value", "allowed_mime_types: поддерживаются только "+strings.Join(SupportedPhotoMIME, ", "))
		}

		if seen[m] {
			return model.Invalid("value", "allowed_mime_types: повторяется "+m)
		}

		seen[m] = true
	}

	return nil
}

func validateScopeName(scope, name string) error {

	if !slices.Contains(model.Scopes, scope) {
		return model.Invalid("scope", "неизвестный scope")
	}

	if !nameRe.MatchString(name) {
		return model.Invalid("name", "только латиница в нижнем регистре, цифры и _, до 64 символов")
	}

	return nil
}

func validateKindType(kind, valueType string) error {

	switch kind {
	case model.KindFlag:

		if valueType != model.ValueTypeBool {
			return model.Invalid("value_type", "у флага тип значения — bool")
		}
	case model.KindConfig:

		if !slices.Contains(model.ValueTypes, valueType) {
			return model.Invalid("value_type", "неизвестный тип значения")
		}
	default:
		return model.Invalid("kind", "kind — flag или config")
	}

	return nil
}

// validateConfigValue проверяет значение, процент и ограничения
func validateConfigValue(key, kind, valueType string, value json.RawMessage, percent *int, constraints *model.NumberConstraints) error {

	if len(value) == 0 {
		return model.Invalid("value", "значение обязательно")
	}

	if len(value) > model.MaxValueBytes {
		return model.Invalid("value", "значение больше 64 КБ")
	}

	if err := onlineconf.CheckValueType(valueType, value); err != nil {
		return model.Invalid("value", err.Error())
	}

	if kind == model.KindFlag {
		if percent == nil || *percent < 0 || *percent > maxRolloutPercent {
			return model.Invalid("rollout_percent", "процент раскатки — целое от 0 до 100")
		}

		if constraints != nil {
			return model.Invalid("constraints", "ограничения задаются только для чисел")
		}

		return nil
	}

	if percent != nil {
		return model.Invalid("rollout_percent", "процент раскатки бывает только у флага")
	}

	switch valueType {
	case model.ValueTypeString:
		var s string
		_ = json.Unmarshal(value, &s)

		if utf8.RuneCountInString(s) > model.MaxStringRunes {
			return model.Invalid("value", "строка длиннее 4096 символов")
		}
	case model.ValueTypeNumber:

		if constraints != nil {
			if constraints.Min != nil && constraints.Max != nil && *constraints.Min > *constraints.Max {
				return model.Invalid("constraints", "min больше max")
			}

			var n float64
			_ = json.Unmarshal(value, &n)

			if constraints.Integer && n != math.Trunc(n) {
				return model.Invalid("value", "значение должно быть целым числом")
			}

			if (constraints.Min != nil && n < *constraints.Min) || (constraints.Max != nil && n > *constraints.Max) {
				return model.Invalid("value", rangeMessage(constraints))
			}
		}
	}

	if constraints != nil && valueType != model.ValueTypeNumber {
		return model.Invalid("constraints", "ограничения задаются только для чисел")
	}

	if v, ok := keyValidators[key]; ok {
		return v(value)
	}

	return nil
}

func rangeMessage(c *model.NumberConstraints) string {

	kind := "число"

	if c.Integer {
		kind = "целое число"
	}

	switch {
	case c.Min != nil && c.Max != nil:
		return fmt.Sprintf("значение должно быть %s от %g до %g", kindWord(kind), *c.Min, *c.Max)
	case c.Min != nil:
		return fmt.Sprintf("значение должно быть %s не меньше %g", kindWord(kind), *c.Min)
	default:
		return fmt.Sprintf("значение должно быть %s не больше %g", kindWord(kind), *c.Max)
	}
}

func kindWord(k string) string {

	if k == "целое число" {
		return "целым числом"
	}

	return "числом"
}
