-- Скопировано из services/chat/internal/repository/chat_repository.go; $1..$n заменены переменными pgbench/psql.
SELECT
    chat.id,
    chat.match_id,
    peer.user_id,
    viewer.seen_at IS NULL,
    unread.message_count,
    chat.created_at,
    COALESCE(last_message.created_at, chat.created_at),
    viewer.card_version,
    last_message.id,
    last_message.seq,
    last_message.sender_id,
    last_message.type,
    CASE WHEN last_message.deleted_at IS NULL THEN LEFT(last_message.body, 100) END,
    CASE WHEN last_message.deleted_at IS NULL THEN last_message.duration_seconds END,
    last_message.created_at,
    CASE WHEN last_message.sender_id = viewer.user_id
        THEN last_message.seq <= peer.last_read_seq END
FROM chat_member AS viewer
JOIN chat ON chat.id = viewer.chat_id
JOIN chat_member AS peer
    ON peer.chat_id = chat.id AND peer.user_id <> viewer.user_id
CROSS JOIN LATERAL (
    SELECT COUNT(*) AS message_count
    FROM message
    WHERE message.chat_id = chat.id
        AND message.seq > viewer.last_read_seq
        AND message.sender_id <> viewer.user_id
        AND message.deleted_at IS NULL
) AS unread
LEFT JOIN LATERAL (
    SELECT id, seq, sender_id, type, body, duration_seconds, created_at, deleted_at
    FROM message
    WHERE message.chat_id = chat.id
    ORDER BY seq DESC
    LIMIT 1
) AS last_message ON TRUE
WHERE viewer.user_id = :viewer
ORDER BY COALESCE(last_message.created_at, chat.created_at) DESC, chat.id DESC
LIMIT :lim OFFSET :off
