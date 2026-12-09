-- Администратор выполняет в нужной БД; пароль задаётся через \password.
BEGIN;
CREATE ROLE kvmm_monitor LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
GRANT pg_monitor TO kvmm_monitor;
DO $$ BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO kvmm_monitor', current_database());
END $$;
COMMIT;
