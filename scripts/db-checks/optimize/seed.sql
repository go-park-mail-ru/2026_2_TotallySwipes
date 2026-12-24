-- Тестовые данные для нагрузки ленты, мэтчей и чатов.
-- Выполняется администратором стенда после миграций. Размер задаётся переменной users:
--   psql -v users=100000 -f seed.sql
-- Данные детерминированы (setseed), поэтому прогоны «до» и «после» идут на одинаковом наборе.

\set ON_ERROR_STOP on
\if :{?users}
\else
\set users 100000
\endif

-- На время генерации отключаем проверки внешних ключей: данные согласованы по построению.
SET session_replication_role = replica;
SET synchronous_commit = off;
SELECT setseed(0.42);

-- Города с долей пользователей: несколько крупных и длинный хвост маленьких.
CREATE TEMP TABLE seed_city (name text, weight float8, lon float8, lat float8);
INSERT INTO seed_city VALUES
    ('Москва', 30, 37.62, 55.75), ('Санкт-Петербург', 14, 30.31, 59.94),
    ('Новосибирск', 5, 82.92, 55.03), ('Екатеринбург', 5, 60.60, 56.84),
    ('Казань', 4, 49.11, 55.79), ('Нижний Новгород', 4, 44.00, 56.33),
    ('Челябинск', 3, 61.40, 55.16), ('Самара', 3, 50.10, 53.20),
    ('Омск', 3, 73.37, 54.99), ('Ростов-на-Дону', 3, 39.72, 47.23),
    ('Уфа', 3, 55.97, 54.74), ('Красноярск', 3, 92.87, 56.01),
    ('Воронеж', 2, 39.20, 51.66), ('Пермь', 2, 56.25, 58.01),
    ('Волгоград', 2, 44.52, 48.71), ('Краснодар', 2, 38.98, 45.04),
    ('Тюмень', 1.5, 65.53, 57.15), ('Ижевск', 1.5, 53.21, 56.85),
    ('Барнаул', 1, 83.78, 53.35), ('Иркутск', 1, 104.28, 52.29),
    ('Ярославль', 1, 39.89, 57.63), ('Владивосток', 1, 131.89, 43.12),
    ('Томск', 1, 84.95, 56.48), ('Оренбург', 1, 55.10, 51.77),
    ('Калининград', 0.8, 20.51, 54.71), ('Тула', 0.8, 37.62, 54.19),
    ('Мурманск', 0.5, 33.08, 68.97), ('Псков', 0.4, 28.33, 57.82),
    ('Петрозаводск', 0.4, 34.35, 61.79), ('Магадан', 0.2, 150.80, 59.56);

CREATE TEMP TABLE seed_city_range AS
SELECT name, lon, lat,
       coalesce(sum(weight) OVER w_before, 0) / total AS range_from,
       sum(weight) OVER w_upto / total AS range_to
FROM seed_city, (SELECT sum(weight) AS total FROM seed_city) AS totals
WINDOW w_before AS (ORDER BY weight DESC, name ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
       w_upto AS (ORDER BY weight DESC, name ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW);

BEGIN;

-- Пользователи: 2% заблокированы модератором.
INSERT INTO public."user" (id, email, password_hash, is_disabled, created_at, updated_at)
OVERRIDING SYSTEM VALUE
SELECT g, 'seed-' || g || '@example.com', 'seed-hash', random() < 0.02, ts, ts
FROM generate_series(1, :users) AS g,
     LATERAL (SELECT now() - random() * interval '365 days' + g * interval '0 s' AS ts) AS t;

INSERT INTO public.profile (id, user_id, created_at, updated_at)
OVERRIDING SYSTEM VALUE
SELECT id, id, created_at, created_at FROM public."user";

-- Первая версия анкеты; у 5% анкета не заполнена и в ленту не попадает.
INSERT INTO public.profile_version (profile_id, revision, recorded_at, name, birth_date, sex,
                                    dating_goal, about_me, education, smoking, alcohol, height)
SELECT p.id, 1, p.created_at,
       CASE WHEN incomplete THEN NULL ELSE 'Пользователь ' || p.id END,
       CASE WHEN incomplete THEN NULL ELSE current_date - (18 * 365 + (random() * 22 * 365)::int) END,
       CASE WHEN incomplete THEN NULL WHEN p.id % 2 = 0 THEN 'male' ELSE 'female' END,
       CASE WHEN incomplete THEN NULL
            ELSE (ARRAY['relationship', 'friendship', 'casual'])[1 + (random() * 2.999)::int] END,
       'Анкета для нагрузочного теста',
       (ARRAY['secondary', 'vocational', 'incomplete_higher', 'higher', 'degree'])[1 + (random() * 4.999)::int],
       (ARRAY['negative', 'neutral', 'positive'])[1 + (random() * 2.999)::int],
       (ARRAY['negative', 'neutral', 'positive'])[1 + (random() * 2.999)::int],
       150 + (random() * 50)::int
FROM public.profile AS p,
     LATERAL (SELECT random() < 0.05 + p.id * 0 AS incomplete) AS i;

-- 30% анкет редактировались: вторая версия копирует первую с новым текстом.
INSERT INTO public.profile_version (profile_id, revision, recorded_at, name, birth_date, sex,
                                    dating_goal, about_me, education, smoking, alcohol, height)
SELECT profile_id, 2, recorded_at + interval '1 day', name, birth_date, sex,
       dating_goal, 'Обновлённая анкета', education, smoking, alcohol, height
FROM public.profile_version
WHERE revision = 1 AND random() < 0.3;

-- Половина пользователей прошла психотест.
INSERT INTO public.profile_psycho (profile_id, revision, recorded_at, openness, conscientiousness,
                                   extraversion, agreeableness, neuroticism, personality_type)
SELECT id, 1, created_at,
       round(random()::numeric, 2), round(random()::numeric, 2), round(random()::numeric, 2),
       round(random()::numeric, 2), round(random()::numeric, 2),
       (ARRAY['EXPLORER', 'VISIONARY', 'STRATEGIST', 'INVENTOR', 'DREAMER', 'CURATOR', 'INSPIRER',
              'DEBATER', 'ORGANIZER', 'CONNECTOR', 'COMPANION', 'DRIVER', 'ANCHOR',
              'CRAFTSPERSON', 'OBSERVER', 'KEEPER'])[1 + (random() * 15.999)::int]
FROM public.profile
WHERE random() < 0.5;

-- У 90% анкет от одной до трёх фотографий.
INSERT INTO public.photo (profile_id, storage_key, position, created_at, updated_at)
SELECT p.id, 'seed/' || p.id || '/' || pos, pos, p.created_at, p.created_at
FROM public.profile AS p
CROSS JOIN LATERAL generate_series(1, CASE WHEN random() < 0.9 + p.id * 0
                                           THEN 1 + (random() * 2.999)::int ELSE 0 END) AS pos;

-- Фильтр поиска у 92%: обычно противоположный пол, возраст вокруг своего.
INSERT INTO public.search_filter (user_id, sex, age_from, age_to, created_at, updated_at)
SELECT v.profile_id,
       CASE WHEN r < 0.85 THEN CASE v.sex WHEN 'male' THEN 'female' ELSE 'male' END
            WHEN r < 0.95 THEN 'all' ELSE v.sex END,
       greatest(18, age - 5), least(100, age + 7), v.recorded_at, v.recorded_at
FROM public.profile_version AS v,
     LATERAL (SELECT random() + v.id * 0 AS r,
                     date_part('year', age(current_date, v.birth_date))::int AS age) AS a
WHERE v.revision = 1 AND v.sex IS NOT NULL AND random() < 0.92;

-- Местоположение у 95%. Часть городов записана в другом регистре или с пробелами,
-- поэтому лента сравнивает lower(btrim(city)).
INSERT INTO public.user_location (user_id, city, district, coordinates, created_at, updated_at)
SELECT u.id,
       CASE WHEN spelling < 0.1 THEN lower(c.name)
            WHEN spelling < 0.15 THEN c.name || ' '
            ELSE c.name END,
       NULL,
       ST_SetSRID(ST_MakePoint(c.lon + random() * 0.3, c.lat + random() * 0.3), 4326)::geography,
       u.created_at, u.created_at
FROM public."user" AS u,
     LATERAL (SELECT random() + u.id * 0 AS pick, random() + u.id * 0 AS spelling) AS r
JOIN seed_city_range AS c ON r.pick >= c.range_from AND r.pick < c.range_to
WHERE random() < 0.95;

-- Свайпы: в среднем 30 на пользователя. Цель вычисляется формулой, поэтому пары
-- (автор, анкета) не повторяются и генерация обходится без ON CONFLICT.
INSERT INTO public.swipe (author_id, target_profile_id, action, created_at, updated_at)
SELECT u, target, action, ts, ts
FROM generate_series(1, :users) AS u
CROSS JOIN LATERAL generate_series(1, (random() * 60)::int + u * 0) AS i
CROSS JOIN LATERAL (
    SELECT ((u::bigint * 7919 + i::bigint * 104729) % :users) + 1 AS target,
           CASE WHEN r < 0.6 THEN 'like' WHEN r < 0.95 THEN 'dislike' ELSE 'super_like' END AS action,
           now() - random() * interval '180 days' AS ts
    FROM (SELECT random() + u * 0 AS r) AS rr
) AS s
WHERE target <> u;

-- Мэтчи: в среднем 3 на пользователя как инициатора, у популярных больше.
INSERT INTO public.match (first_user_id, second_user_id, created_at, updated_at,
                          first_user_seen_at, second_user_seen_at)
SELECT DISTINCT ON (least(u, v), greatest(u, v))
       least(u, v), greatest(u, v), ts, ts,
       CASE WHEN random() < 0.7 THEN ts END, CASE WHEN random() < 0.7 THEN ts END
FROM generate_series(1, :users) AS u
CROSS JOIN LATERAL generate_series(1, (random() * (CASE WHEN u % 100 = 0 THEN 60 ELSE 6 END))::int + u * 0) AS j
CROSS JOIN LATERAL (
    SELECT ((u::bigint * 31337 + j::bigint * 7919) % :users) + 1 AS v,
           now() - random() * interval '180 days' AS ts
) AS m
WHERE v <> u
ORDER BY least(u, v), greatest(u, v);

-- Чаты у 70% мэтчей.
INSERT INTO public.chat (match_id, created_at)
SELECT id, created_at FROM public.match WHERE random() < 0.7;

CREATE TEMP TABLE seed_chat AS
SELECT chat.id AS chat_id, chat.created_at, m.first_user_id, m.second_user_id,
       (random() * 25)::int AS messages
FROM public.chat
JOIN public.match AS m ON m.id = chat.match_id;

INSERT INTO public.chat_member (chat_id, user_id, seen_at, last_read_seq)
SELECT chat_id, member, created_at, greatest(0, messages - (random() * 5)::int)
FROM seed_chat
CROSS JOIN LATERAL (VALUES (first_user_id), (second_user_id)) AS members(member);

INSERT INTO public.chat_sequence (chat_id, last_seq)
SELECT chat_id, messages FROM seed_chat;

INSERT INTO public.message (chat_id, seq, sender_id, type, body, created_at, updated_at)
SELECT chat_id, seq,
       CASE WHEN seq % 2 = 0 THEN first_user_id ELSE second_user_id END,
       'text', 'Сообщение ' || seq,
       created_at + seq * interval '3 minutes', created_at + seq * interval '3 minutes'
FROM seed_chat
CROSS JOIN LATERAL generate_series(1, messages) AS seq;

COMMIT;

SET session_replication_role = origin;

-- Счётчики identity продолжаются после сгенерированных ID.
SELECT setval(pg_get_serial_sequence('public.user', 'id'), (SELECT max(id) FROM public."user"));
SELECT setval(pg_get_serial_sequence('public.profile', 'id'), (SELECT max(id) FROM public.profile));

VACUUM ANALYZE;

SELECT 'user' AS "table", count(*) FROM public."user"
UNION ALL SELECT 'profile_version', count(*) FROM public.profile_version
UNION ALL SELECT 'photo', count(*) FROM public.photo
UNION ALL SELECT 'user_location', count(*) FROM public.user_location
UNION ALL SELECT 'swipe', count(*) FROM public.swipe
UNION ALL SELECT 'match', count(*) FROM public.match
UNION ALL SELECT 'chat', count(*) FROM public.chat
UNION ALL SELECT 'message', count(*) FROM public.message;
