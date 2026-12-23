package model

import "errors"

var (
	ErrPhotoRejected                  = errors.New("photo rejected by moderation")
	ErrPhotoAnimalRejected            = errors.New("photo rejected: cat or dog detected")
	ErrInvalidPhotoModerationInput    = errors.New("invalid photo moderation input")
	ErrPhotoModerationUnavailable     = errors.New("photo moderation unavailable")
	ErrPhotoModerationQueueFull       = errors.New("photo moderation queue full")
	ErrPhotoModerationTimeout         = errors.New("photo moderation timeout")
	ErrInvalidPhotoModerationResponse = errors.New("invalid photo moderation response")

	ErrNotFound               = errors.New("not found")
	ErrLocationRequired       = errors.New("location required")
	ErrInvalidFeedRequest     = errors.New("invalid feed request")
	ErrInvalidMatchesRequest  = errors.New("invalid matches request")
	ErrInvalidTestRequest     = errors.New("invalid test request")
	ErrInvalidAnswers         = errors.New("invalid test answers")
	ErrTestNotFound           = errors.New("test not found")
	ErrProfileNotFound        = errors.New("profile not found")
	ErrTestResultNotFound     = errors.New("test result not found")
	ErrProfileRequired        = errors.New("profile required")
	ErrInvalidBigFive         = errors.New("invalid Big Five")
	ErrInvalidTestDefinition  = errors.New("invalid test definition")
	ErrInvalidPhotoStorageKey = errors.New("invalid photo storage key")
	ErrUnknownTag             = errors.New("unknown tag")
	ErrPhotoLimit             = errors.New("photo limit reached")
	// ErrLastPhoto - нельзя удалить единственное фото заполненной анкеты
	ErrLastPhoto     = errors.New("last photo of completed profile")
	ErrPhotoNotFound = errors.New("photo not found")
	// ErrPhotoOrderMismatch - новый порядок не совпадает с текущим набором фото анкеты
	ErrPhotoOrderMismatch = errors.New("photo order mismatch")

	ErrLocationPreviewUnavailable = errors.New("location preview unavailable")
	ErrInvalidCoordinates         = errors.New("invalid coordinates")
	ErrLocationNotFound           = errors.New("location not found")
	ErrCityNotFound               = errors.New("city not found")
	ErrGeocoderTimeout            = errors.New("geocoder timeout")
	ErrGeocoderQuotaExceeded      = errors.New("geocoder quota exceeded")
	ErrGeocoderUnavailable        = errors.New("geocoder unavailable")
)
