-- Скопировано из services/profile/internal/repository/postgres/profile_repository.go; $1..$n заменены переменными pgbench/psql.
SELECT p.id, p.user_id, p.created_at, p.updated_at,
           EXISTS (SELECT 1 FROM search_filter WHERE user_id = p.user_id), l.city,
           v.id, v.recorded_at, v.name, v.birth_date, v.sex, v.dating_goal, v.about_me,
           v.education, v.work, v.smoking, v.alcohol, v.height,
           ps.id, ps.recorded_at,
           ps.openness, ps.conscientiousness, ps.extraversion, ps.agreeableness, ps.neuroticism,  EXISTS (
                SELECT 1
                FROM swipe s
                JOIN profile viewer ON viewer.id = s.target_profile_id
                WHERE s.author_id = p.user_id
                AND viewer.user_id = :viewer
                AND s.action IN ('like', 'super_like')
            ) AS liked_me FROM profile AS p
            JOIN public."user" AS candidate_user ON candidate_user.id = p.user_id
            LEFT JOIN LATERAL (
                SELECT * FROM profile_version WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
            ) AS v ON true
            LEFT JOIN LATERAL (
                SELECT * FROM profile_psycho WHERE profile_id = p.id ORDER BY revision DESC LIMIT 1
            ) AS ps ON true
            JOIN user_location AS l ON l.user_id = p.user_id
            JOIN user_location AS v_location ON v_location.user_id = :viewer
            LEFT JOIN user_location AS cursor_location ON cursor_location.user_id = :cursor
            WHERE p.user_id <> :viewer
            AND candidate_user.is_disabled = FALSE
            AND v.name IS NOT NULL AND v.birth_date IS NOT NULL AND v.sex IS NOT NULL
            AND v.dating_goal IS NOT NULL
            AND EXISTS (SELECT 1 FROM photo WHERE profile_id = p.id)
            AND EXISTS (SELECT 1 FROM search_filter WHERE user_id = p.user_id)
            AND NOT EXISTS (
                SELECT 1 FROM search_filter AS f WHERE f.user_id = :viewer
                    AND ((f.sex <> 'all' AND f.sex <> v.sex)
                    OR date_part('year', age(:today::date, v.birth_date)) NOT BETWEEN f.age_from AND f.age_to))
            AND NOT EXISTS (
                SELECT 1 FROM swipe AS my_swipe
                WHERE my_swipe.author_id = :viewer
                AND my_swipe.target_profile_id = p.id)
    AND lower(btrim(l.city)) = lower(btrim(v_location.city))
    AND p.user_id > :cursor
    AND (:cursor = 0 OR lower(btrim(cursor_location.city)) = lower(btrim(v_location.city)))
    ORDER BY p.user_id ASC LIMIT :lim
