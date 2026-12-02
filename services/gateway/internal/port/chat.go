package port

import "dating-app/services/gateway/internal/model"

type ChatEventStream interface {
	Recv() (*model.ChatEvent, error)
}
