BEGIN;

DROP TABLE onlineconf.flag_override, onlineconf.history, onlineconf.admin;
DROP TABLE onlineconf.config, onlineconf.state;
DROP SCHEMA onlineconf;
ALTER SCHEMA onlineconf_dev3 RENAME TO onlineconf;

COMMIT;
