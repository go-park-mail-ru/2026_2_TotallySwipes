package model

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
