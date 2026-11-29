package model

import "errors"

const MaxReportTextLength = 10000

var (
	ErrInvalidReportTarget  = errors.New("invalid report target")
	ErrInvalidReportText    = errors.New("invalid report text")
	ErrReportTargetNotFound = errors.New("report target not found")
)

type ReportInput struct {
	TargetUserID int64
	Text         string
}
