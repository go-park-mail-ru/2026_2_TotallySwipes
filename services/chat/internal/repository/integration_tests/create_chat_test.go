//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"dating-app/services/chat/internal/model"
	"dating-app/services/chat/internal/repository"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestCreateChatWithSystemMessage(t *testing.T) {

	dsn := os.Getenv("TEST_HISTORY_DATABASE_URL")

	if dsn == "" {
		t.Fatal("TEST_HISTORY_DATABASE_URL is not set; run make test-integration")
	}

	db, err := sql.Open("pgx", dsn)

	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	var users [2]int64

	for i := range users {

		if err := db.QueryRow(`INSERT INTO "user" (email,password_hash) VALUES ($1,'test-hash') RETURNING id`,
			fmt.Sprintf("chat-%s@example.com", uuid.NewString())).Scan(&users[i]); err != nil {
			t.Fatal(err)
		}
	}

	var matchID int64

	if err := db.QueryRow(`
		INSERT INTO match (first_user_id, second_user_id, access_to_message, creation_reason, initiator_user_id)
		VALUES ($1, $2, TRUE, 'super_like', $1) RETURNING id`, users[0], users[1]).Scan(&matchID); err != nil {
		t.Fatal(err)
	}

	defer func() {
		db.Exec(`DELETE FROM message WHERE chat_id IN (SELECT id FROM chat WHERE match_id=$1)`, matchID)
		db.Exec(`DELETE FROM chat_sequence WHERE chat_id IN (SELECT id FROM chat WHERE match_id=$1)`, matchID)
		db.Exec(`DELETE FROM chat_member WHERE chat_id IN (SELECT id FROM chat WHERE match_id=$1)`, matchID)
		db.Exec(`DELETE FROM chat WHERE match_id=$1`, matchID)
		db.Exec(`DELETE FROM chat_user_state WHERE user_id IN ($1,$2)`, users[0], users[1])
		db.Exec(`DELETE FROM match WHERE id=$1`, matchID)
		db.Exec(`DELETE FROM "user" WHERE id IN ($1,$2)`, users[0], users[1])
	}()

	const text = "Чат создан благодаря суперлайку"
	repo := repository.NewChatRepository(db)
	chat, err := repo.CreateChat(ctx, matchID, users[0], users[1], text)

	if err != nil {
		t.Fatal(err)
	}

	message := chat.SystemMessage

	if !chat.Created || message == nil || message.SenderID != nil || message.Seq != 1 ||
		message.Type != model.ChatMessageTypeSystem || message.Text == nil || *message.Text != text {
		t.Fatalf("chat = %+v, message = %+v", chat, message)
	}

	// Повторный вызов возвращает тот же чат и не добавляет второе сообщение.
	repeated, err := repo.CreateChat(ctx, matchID, users[0], users[1], text)

	if err != nil || repeated.Created || repeated.ID != chat.ID || repeated.SystemMessage != nil {
		t.Fatalf("repeated chat = %+v, error = %v", repeated, err)
	}

	for _, userID := range users {

		state, err := repo.GetChatState(ctx, userID, chat.ID)

		if err != nil {
			t.Fatal(err)
		}

		if state.LastSeq != 1 || state.UnreadCount != 0 || state.LastMessage == nil ||
			state.LastMessage.SenderID != nil || state.LastMessage.IsReadByPeer != nil {
			t.Fatalf("chat state = %+v", state)
		}

		summary, err := repo.GetSummary(ctx, userID)

		if err != nil || summary.NewChatsCount != 1 || summary.UnreadMessagesCount != 0 || summary.UnreadChatsCount != 0 {
			t.Fatalf("summary = %+v, error = %v", summary, err)
		}
	}

	// Следующее сообщение пользователя продолжает нумерацию и считается непрочитанным.
	sent, created, err := repo.CreateMessage(ctx, users[0], model.ChatSendMessage{ChatID: chat.ID, ClientMessageID: "first", Text: "Привет"})

	if err != nil || !created || sent.Seq != 2 {
		t.Fatalf("sent = %+v, created = %v, error = %v", sent, created, err)
	}

	page, err := repo.GetChats(ctx, users[1], model.ChatListQuery{})

	if err != nil || len(page.Items) != 1 || page.Items[0].UnreadCount != 1 {
		t.Fatalf("page = %+v, error = %v", page, err)
	}
}
