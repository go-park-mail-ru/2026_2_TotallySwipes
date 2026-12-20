package model

import "time"

type Chat struct {
	ID        int64
	MatchID   int64
	CreatedAt time.Time
}

type MatchCreationReason string

const MatchCreationReasonSuperLike MatchCreationReason = "super_like"

type CreatedChat struct {
	ID            int64
	Created       bool
	SystemMessage *StoredMessage
}

type ChatMember struct {
	ChatID      int64
	UserID      int64
	SeenAt      *time.Time
	LastReadSeq int64
}

type StoredMessage struct {
	ID              int64
	ChatID          int64
	ClientMessageID *string
	Seq             int64
	SenderID        *int64
	Type            ChatMessageType
	Text            *string
	StorageKey      *string
	DurationSeconds *float64
	CreatedAt       time.Time
	UpdatedAt       time.Time
	EditedAt        *time.Time
	DeletedAt       *time.Time
	Version         int64
}

type ChatState struct {
	Chat   Chat
	Viewer ChatMember
	Peer   ChatMember

	ViewerDisabled bool
	PeerDisabled   bool

	MatchExists       bool
	ViewerBlockedPeer bool
	PeerBlockedViewer bool

	LastSeq     int64
	UnreadCount int64
	LastMessage *ChatLastMessage
	CardVersion int64

	LastActivityAt       time.Time
	MatchAllowsMessaging bool
}

type ChatProfile struct {
	UserID    int64
	Name      *string
	Age       *int
	AvatarURL *string
	Tags      []string
}

type StoredMessagesPage struct {
	Items      []StoredMessage
	Direction  ChatPageDirection
	NextCursor *int64
	HasMore    bool
}

type ChatSendMedia struct {
	ChatID          int64
	ClientMessageID string
	Type            ChatMessageType
	Data            []byte
}

type MediaInfo struct {
	ContentType     string
	DurationSeconds float64
}

type StoredMediaMessage struct {
	Message StoredMessage
	SHA256  string
}

type ChatCreateMedia struct {
	ChatID          int64
	ClientMessageID string
	Type            ChatMessageType
	StorageKey      string
	DurationSeconds float64
	SHA256          string
}
