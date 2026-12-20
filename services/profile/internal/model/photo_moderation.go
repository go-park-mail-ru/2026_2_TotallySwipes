package model

type PhotoModerationResult struct {
	Allowed           bool
	NudityDetected    bool
	BlockedImageMatch bool
	AnimalDetected    bool
}
