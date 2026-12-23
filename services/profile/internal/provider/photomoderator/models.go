package photomoderator

type moderationResponse struct {
	Allowed           *bool `json:"allowed"`
	NudityDetected    *bool `json:"nudity_detected"`
	BlockedImageMatch *bool `json:"blocked_image_match"`
	AnimalDetected    bool  `json:"animal_detected"`
}
