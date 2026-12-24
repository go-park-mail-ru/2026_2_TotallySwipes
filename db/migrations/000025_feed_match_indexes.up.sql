BEGIN;

-- Лента: кандидаты из города зрителя по возрастанию user_id (feedSameCitySQL).
CREATE INDEX user_location_city_idx ON public.user_location (lower(btrim(city)), user_id);

-- Лента: «лайкнул меня» ищет свайпы по анкете зрителя (liked_me в feedSelectBase).
-- Индекс также нужен каскадному удалению анкеты: внешний ключ swipe_profile.
CREATE INDEX swipe_target_idx ON public.swipe (target_profile_id, author_id) INCLUDE (action);

-- Мэтчи: условие first_user_id = $1 OR second_user_id = $1; первая половина
-- уже покрыта уникальным ключом (first_user_id, second_user_id).
CREATE INDEX match_second_user_idx ON public."match" (second_user_id);

COMMIT;
