package model

import (
	"errors"
	"time"
)

const MaxReportTextLength = 10000

const (
	ReportsDefaultLimit = 20
	ReportsMaxLimit     = 100
)

var (
	ErrInvalidReportTarget  = errors.New("invalid report target")
	ErrInvalidReportText    = errors.New("invalid report text")
	ErrReportTargetNotFound = errors.New("report target not found")
	ErrInvalidReportsQuery  = errors.New("invalid reports query")
	ErrReportAdminRequired  = errors.New("report admin access required")
)

type ReportInput struct {
	TargetUserID int64
	Text         string
	Reason       ReportReason
}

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
	Reason         ReportReason
	Text           string
	Status         ReportStatus
	CreatedAt      time.Time
	ReviewedBy     *int64
	ReviewedAt     *time.Time
	ReviewComment  *string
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

func (r ReportReason) Valid() bool {

	switch r {
	case ReportReasonSpam, ReportReasonScam, ReportReasonFakeProfile, ReportReasonHarassment, ReportReasonThreats, ReportReasonInappropriateContent, ReportReasonOther:
		return true
	default:
		return false
	}
}

const MaxReportReviewCommentLength = 1000

var (
	ErrInvalidReportReview   = errors.New("invalid report review")
	ErrReportNotFound        = errors.New("report not found")
	ErrReportAlreadyReviewed = errors.New("report already reviewed")
	ErrReportAuthUnavailable = errors.New("report auth unavailable")
	ErrInvalidReportReason   = errors.New("invalid report reason")
)

type ReportReviewInput struct {
	Status    ReportStatus
	BlockUser bool
	Comment   *string
}
