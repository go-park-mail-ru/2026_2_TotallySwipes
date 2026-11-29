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

type ReportStatus string

const (
	ReportStatusPending  ReportStatus = "pending"
	ReportStatusResolved ReportStatus = "resolved"
	ReportStatusRejected ReportStatus = "rejected"
)
