package grpc

import (
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/chat/internal/model"
)

func reportFromProto(request *chatpb.CreateReportRequest) model.ReportInput {

	return model.ReportInput{
		TargetUserID: request.GetTargetUserId(),
		Text:         request.GetText(),
	}
}
