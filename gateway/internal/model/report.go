package model

import "time"

const (
	ReportsDefaultLimit = 20
	ReportsMaxLimit     = 100
)

type ReportsQuery struct {
	Limit  int
	Cursor *string
}

type ReportPage struct {
	Items      []Report
	NextCursor *string
}

type Report struct {
	ID             int64
	AuthorID       int64
	ReportedUserID int64
	Reason         string
	Text           string
	Status         string
	CreatedAt      time.Time
	ReviewedBy     *int64
	ReviewedAt     *time.Time
	ReviewComment  *string
}

const MaxReportTextLength = 10000

type ReportInput struct {
	TargetUserID int64
	Text         string
}
