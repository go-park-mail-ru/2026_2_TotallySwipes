-- Скопировано из services/matching/internal/repository/postgres/match_repository.go; $1..$n заменены переменными pgbench/psql.
    SELECT count(*),
           count(*) FILTER (WHERE CASE WHEN first_user_id = :viewer THEN first_user_seen_at ELSE second_user_seen_at END IS NULL)
FROM match AS matching
JOIN public."user" AS partner
  ON partner.id = CASE WHEN matching.first_user_id = :viewer THEN matching.second_user_id ELSE matching.first_user_id END
WHERE (matching.first_user_id = :viewer OR matching.second_user_id = :viewer)
  AND partner.is_disabled = FALSE
