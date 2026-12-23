\set ON_ERROR_STOP on

SELECT current_database() AS database_name \gset

BEGIN;

REVOKE ALL PRIVILEGES ON DATABASE :"database_name" FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- Auth, Profile, Matching, Chat, OnlineConf и мониторинг подключаются к текущей базе данных.
GRANT CONNECT ON DATABASE :"database_name"
    TO auth_app, profile_app, matching_app, chat_app, onlineconf_app, monitor;

-- Auth, Profile, Matching, Chat и OnlineConf обращаются к таблицам в схеме public.
GRANT USAGE ON SCHEMA public
    TO auth_app, profile_app, matching_app, chat_app, onlineconf_app;

-- Auth читает учётные данные для входа и создаёт аккаунты при регистрации.
GRANT SELECT (id, email, password_hash, is_disabled), INSERT (email, password_hash)
    ON TABLE public."user"
    TO auth_app;

-- Auth блокирует аккаунты по решению администратора.
GRANT UPDATE (is_disabled, updated_at) ON TABLE public."user" TO auth_app;

-- Auth проверяет права администратора перед блокировкой аккаунта.
GRANT USAGE ON SCHEMA onlineconf TO auth_app;

-- Auth читает список администраторов без права изменять его.
GRANT SELECT ON TABLE onlineconf.admin TO auth_app;

-- Auth создаёт пустую анкету в той же транзакции, что и аккаунт.
GRANT INSERT (user_id)
    ON TABLE public.profile
    TO auth_app;

-- Auth использует генераторы ID аккаунтов и пустых анкет при регистрации.
GRANT USAGE ON SEQUENCE public.user_id_seq, public.profile_id_seq
    TO auth_app;

-- Profile исключает забаненные аккаунты при поиске кандидатов ленты.
GRANT SELECT (id, is_disabled) ON TABLE public."user" TO profile_app;

-- Profile читает анкету и блокирует её строку при изменении анкеты или фотографий.
GRANT SELECT, UPDATE
    ON TABLE public.profile
    TO profile_app;

-- Profile читает и сохраняет новые версии анкеты, результаты тестов, ответы и теги версии.
GRANT SELECT, INSERT
    ON TABLE public.profile_version, public.profile_psycho,
             public.user_answer, public.profile_tag
    TO profile_app;

-- Profile получает доступные теги из справочника без возможности менять их.
GRANT SELECT ON TABLE public.tag
    TO profile_app;

-- Profile добавляет, переставляет и удаляет фотографии анкеты.
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.photo
    TO profile_app;

-- Profile читает и сохраняет фильтры поиска и местоположение пользователя.
GRANT SELECT, INSERT, UPDATE
    ON TABLE public.search_filter, public.user_location
    TO profile_app;

-- Profile пока читает свайпы и мэтчи в существующих запросах ленты и анкеты собеседника.
GRANT SELECT ON TABLE public.swipe, public."match"
    TO profile_app;

-- Profile использует генераторы ID версий анкеты, результатов тестов и фотографий.
GRANT USAGE ON SEQUENCE public.profile_version_id_seq,
                        public.profile_psycho_id_seq,
                        public.photo_id_seq
    TO profile_app;

-- Matching читает анкеты, результаты тестов, фото, теги, фильтры и геолокацию для ленты и списка мэтчей.
GRANT SELECT
    ON TABLE public.profile, public.profile_version, public.profile_psycho,
             public.photo, public.tag, public.profile_tag,
             public.search_filter, public.user_location
    TO matching_app;

-- Matching читает ID для блокировки строк при свайпах и статус бана для списка мэтчей.
GRANT SELECT (id, is_disabled) ON TABLE public."user"
    TO matching_app;

-- Matching нужен UPDATE хотя бы одного столбца для существующего SELECT FOR UPDATE; пароли и статус аккаунта менять нельзя.
GRANT UPDATE (updated_at) ON TABLE public."user"
    TO matching_app;

-- Matching разрешает администраторам просмотр анкеты без мэтча.
GRANT USAGE ON SCHEMA onlineconf TO matching_app;
GRANT SELECT (user_id) ON TABLE onlineconf.admin TO matching_app;

-- Matching читает и сохраняет свайпы, создаёт мэтчи и отмечает их просмотренными.
GRANT SELECT, INSERT, UPDATE
    ON TABLE public.swipe, public."match"
    TO matching_app;

-- Matching читает, создаёт и снимает блокировки между пользователями.
GRANT SELECT, INSERT, DELETE ON TABLE public.user_block
    TO matching_app;

-- Matching использует генератор ID мэтчей при взаимной симпатии.
GRANT USAGE ON SEQUENCE public.match_id_seq
    TO matching_app;

-- Matching получает ID чата для каждого мэтча в списке симпатий.
GRANT SELECT (id, match_id) ON TABLE public.chat
    TO matching_app;

-- Matching создаёт счета, меняет баланс и сохраняет состояния покупок ЮKassa.
GRANT SELECT, INSERT, UPDATE ON TABLE public.superlike_wallet, public.superlike_payment
    TO matching_app;

-- Matching читает и добавляет операции свайпов и историю начислений и списаний.
GRANT SELECT, INSERT ON TABLE public.swipe_operation, public.superlike_operation
    TO matching_app;

-- Matching использует генераторы ID покупок, свайпов и операций суперлайков.
GRANT USAGE ON SEQUENCE public.superlike_payment_id_seq,
                        public.swipe_operation_id_seq,
                        public.superlike_operation_id_seq
    TO matching_app;

-- Chat читает и создаёт чаты, хранит состояние участников и обновляет счётчики позиций сообщений.
GRANT SELECT, INSERT, UPDATE
    ON TABLE public.chat, public.chat_member, public.chat_sequence, public.chat_user_state
    TO chat_app;

-- Chat читает историю и сохраняет сообщения; редактирование и удаление пока не реализуются.
GRANT SELECT, INSERT ON TABLE public.message
    TO chat_app;

-- Chat проверяет существование мэтча, разрешение переписки и блокировки пары через SQL.
GRANT SELECT ON TABLE public."match", public.user_block
    TO chat_app;

-- Chat проверяет бан аккаунтов, не получая доступа к почте и хешам паролей.
GRANT SELECT (id, is_disabled) ON TABLE public."user"
    TO chat_app;

-- Chat использует генераторы ID чатов и сообщений.
GRANT USAGE ON SEQUENCE public.chat_id_seq, public.message_id_seq
    TO chat_app;

-- Chat читает очередь, создаёт жалобы и сохраняет результат рассмотрения.
GRANT SELECT, INSERT, UPDATE ON TABLE public.report
    TO chat_app;

-- Chat использует генератор ID жалоб.
GRANT USAGE ON SEQUENCE public.report_id_seq
    TO chat_app;

-- Chat обращается к схеме с таблицей администраторов.
GRANT USAGE ON SCHEMA onlineconf TO chat_app;

-- Chat проверяет права администратора перед просмотром и рассмотрением жалоб.
GRANT SELECT ON TABLE onlineconf.admin TO chat_app;

-- OnlineConf хранит настройки в своей схеме; другие сервисы читают их только через gRPC.
GRANT USAGE ON SCHEMA onlineconf
    TO onlineconf_app;

-- OnlineConf читает и меняет настройки, исключения, админов, историю и общую revision.
GRANT SELECT, INSERT, UPDATE
    ON TABLE onlineconf.config
    TO onlineconf_app;
GRANT SELECT, INSERT, UPDATE, DELETE
    ON TABLE onlineconf.flag_override, onlineconf.admin
    TO onlineconf_app;
GRANT SELECT, UPDATE (revision) ON TABLE onlineconf.state
    TO onlineconf_app;
GRANT SELECT, INSERT
    ON TABLE onlineconf.history
    TO onlineconf_app;
GRANT USAGE ON SEQUENCE onlineconf.config_id_seq, onlineconf.history_id_seq
    TO onlineconf_app;

-- OnlineConf находит пользователя по email (исключения, выдача админки) и показывает автора изменений.
GRANT USAGE ON SCHEMA public
    TO onlineconf_app;
GRANT SELECT (id, email) ON TABLE public."user"
    TO onlineconf_app;

-- Мониторинг читает статистику PostgreSQL без прав изменения прикладных таблиц.
GRANT pg_monitor TO monitor;

COMMIT;
