package model

import "time"

const (
	ReportsDefaultLimit = 20
	ReportsMaxLimit     = 100
)

type ReportsQuery struct {
	Limit  int
	Cursor *int64
}

type ReportPage struct {
	Items      []Report
	NextCursor *int64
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
	Reason       ReportReason
}

type ReportReason string

const (
	ReportReasonSpam                 ReportReason = "spam"
	ReportReasonScam                 ReportReason = "scam"
	ReportReasonFakeProfile          ReportReason = "fake_profile"
	ReportReasonHarassment           ReportReason = "harassment"
	ReportReasonThreats              ReportReason = "threats"
	ReportReasonInappropriateContent ReportReason = "inappropriate_content"
	ReportReasonOther                ReportReason = "other"
)

func (r ReportReason) Valid() bool {

	switch r {
	case ReportReasonSpam, ReportReasonScam, ReportReasonFakeProfile, ReportReasonHarassment, ReportReasonThreats, ReportReasonInappropriateContent, ReportReasonOther:
		return true
	default:
		return false
	}
}

const MaxReportReviewCommentLength = 1000

type ReportReviewInput struct {
	Status    string
	BlockUser bool
	Comment   *string
}
