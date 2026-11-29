package model

const MaxReportTextLength = 10000

type ReportInput struct {
	TargetUserID int64
	Text         string
}
