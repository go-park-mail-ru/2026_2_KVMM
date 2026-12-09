-- Администратор выполняет это в целевой базе после перезапуска PostgreSQL
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
-- Применимо к уже существующей роли; новые соединения получат настройки
ALTER ROLE kvmm_app SET statement_timeout = '5s';
ALTER ROLE kvmm_app SET lock_timeout = '1s';
