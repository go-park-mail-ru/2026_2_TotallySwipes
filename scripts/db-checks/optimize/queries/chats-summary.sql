-- Скопировано из services/chat/internal/repository/chat_repository.go; $1..$n заменены переменными pgbench/psql.
WITH user_chats AS (
    SELECT
        member.chat_id,
        member.seen_at,
        COUNT(message.id) AS unread_count
    FROM chat_member AS member
    LEFT JOIN message
        ON message.chat_id = member.chat_id
        AND message.seq > member.last_read_seq
        AND message.sender_id <> member.user_id
        AND message.deleted_at IS NULL
    WHERE member.user_id = :viewer
    GROUP BY member.chat_id, member.seen_at
)
SELECT
    COUNT(*) FILTER (WHERE seen_at IS NULL),
    COUNT(*) FILTER (WHERE unread_count > 0),
    COALESCE(SUM(unread_count), 0)::bigint,
    COALESCE((SELECT summary_version FROM chat_user_state WHERE user_id = :viewer), 1)
FROM user_chats
