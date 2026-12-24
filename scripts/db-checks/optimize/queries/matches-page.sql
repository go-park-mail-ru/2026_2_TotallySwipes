-- Скопировано из services/matching/internal/repository/postgres/match_repository.go; $1..$n заменены переменными pgbench/psql.
SELECT matching.id, chat.id, matching.created_at,
       CASE WHEN matching.first_user_id = :viewer THEN matching.second_user_id ELSE matching.first_user_id END,
       CASE WHEN matching.first_user_id = :viewer THEN matching.first_user_seen_at ELSE matching.second_user_seen_at END IS NULL
FROM match AS matching
JOIN public."user" AS partner
  ON partner.id = CASE WHEN matching.first_user_id = :viewer THEN matching.second_user_id ELSE matching.first_user_id END
LEFT JOIN chat ON chat.match_id = matching.id
WHERE (matching.first_user_id = :viewer OR matching.second_user_id = :viewer) AND matching.id < :before_id
  AND partner.is_disabled = FALSE
ORDER BY matching.id DESC LIMIT :lim
